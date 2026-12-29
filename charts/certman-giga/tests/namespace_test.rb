require "minitest/autorun"
require "open3"
require "yaml"

class NamespaceTest < Minitest::Test
  CHART = File.expand_path("..", __dir__)

  def render(release_namespace, *values)
    output, status = Open3.capture2e(
      "helm", "template", "test-release", CHART, "--namespace", release_namespace,
      "--set", "createIssuerExample=true", *values
    )
    assert status.success?, output
    YAML.parse_stream(output).children.map do |document|
      stream = Psych::Nodes::Stream.new
      stream.children << document
      YAML.safe_load(stream.to_yaml)
    end.compact
  end

  def resource(resources, kind, name = nil)
    matches = resources.select do |item|
      item["kind"] == kind && (name.nil? || item.dig("metadata", "name") == name)
    end
    assert_equal 1, matches.length, "expected exactly one #{kind} #{name}"
    matches.first
  end

  def assert_namespaces(resources, release_namespace, cluster_namespace, account_name)
    %w[Deployment Service ServiceAccount ConfigMap].each do |kind|
      assert_equal release_namespace, resource(resources, kind).dig("metadata", "namespace")
    end
    assert_equal cluster_namespace, resource(resources, "Role").dig("metadata", "namespace")
    assert_equal cluster_namespace, resource(resources, "RoleBinding", "test-release-certman-giga:secret-reader").dig("metadata", "namespace")
    %w[RoleBinding ClusterRoleBinding].each do |kind|
      name = kind == "RoleBinding" ? "secret-reader" : "auth-delegator"
      subject = resource(resources, kind, "test-release-certman-giga:#{name}").fetch("subjects").first
      assert_equal account_name, subject.fetch("name")
      assert_equal release_namespace, subject.fetch("namespace")
    end
  end

  def test_default_cluster_resource_namespace
    resources = render("cert-manager", "--set", "gigahost.apiToken=test-token")
    assert_namespaces(resources, "cert-manager", "cert-manager", "test-release-certman-giga")
    assert_equal "cert-manager", resource(resources, "Secret").dig("metadata", "namespace")
  end

  def test_separate_release_and_cluster_resource_namespaces
    resources = render(
      "webhooks", "--set", "certManager.namespace=pki",
      "--set", "gigahost.apiToken=test-token"
    )
    assert_namespaces(resources, "webhooks", "pki", "test-release-certman-giga")
    binding = resource(resources, "ClusterRoleBinding", "test-release-certman-giga:domain-solver")
    assert_equal "webhooks", binding.dig("subjects", 0, "namespace")
    secret = resource(resources, "Secret")
    assert_equal "pki", secret.dig("metadata", "namespace")
    issuer = resource(resources, "ClusterIssuer")
    ref = issuer.dig("spec", "acme", "solvers", 0, "dns01", "webhook", "config", "apiTokenSecretRef")
    assert_equal secret.dig("metadata", "name"), ref.fetch("name")
  end

  def test_cluster_resource_namespace_defaults_to_release_namespace
    resources = render("webhooks", "--set", "gigahost.apiToken=test-token")
    assert_namespaces(resources, "webhooks", "webhooks", "test-release-certman-giga")
    assert_equal "webhooks", resource(resources, "Secret").dig("metadata", "namespace")
  end

  def test_existing_secret_and_service_account_in_separate_namespace
    resources = render(
      "webhooks", "--set", "gigahost.apiTokenSecretRef.name=existing-token",
      "--set", "certManager.namespace=cert-manager",
      "--set", "serviceAccount.name=custom-account"
    )
    assert_namespaces(resources, "webhooks", "cert-manager", "custom-account")
    assert_empty resources.select { |item| item["kind"] == "Secret" }
    issuer = resource(resources, "ClusterIssuer")
    ref = issuer.dig("spec", "acme", "solvers", 0, "dns01", "webhook", "config", "apiTokenSecretRef")
    assert_equal "existing-token", ref.fetch("name")
  end

  def test_managed_pki_registers_service_and_grants_access
    resources = render("webhooks", "--set", "gigahost.groupName=custom.example",
      "--set", "tls.secretName=serving-tls", "--set", "service.port=8443",
      "--set", "certManager.serviceAccountNamespace=controllers",
      "--set", "certManager.serviceAccountName=custom-controller")
    name = "test-release-certman-giga"
    serving = resource(resources, "Certificate", "#{name}-serving")
    assert_equal "webhooks", serving.dig("metadata", "namespace")
    assert_equal "serving-tls", serving.dig("spec", "secretName")
    assert_includes serving.dig("spec", "dnsNames"), "#{name}.webhooks.svc"
    assert_equal "#{name}-ca", serving.dig("spec", "issuerRef", "name")
    assert_equal true, resource(resources, "Certificate", "#{name}-ca").dig("spec", "isCA")
    assert_equal({}, resource(resources, "Issuer", "#{name}-selfsign").dig("spec", "selfSigned"))
    assert_equal "#{name}-ca", resource(resources, "Issuer", "#{name}-ca").dig("spec", "ca", "secretName")
    deployment = resource(resources, "Deployment")
    assert_equal "serving-tls", deployment.dig("spec", "template", "spec", "volumes", 0, "secret", "secretName")
    api = resource(resources, "APIService")
    assert_equal "v1alpha1.custom.example", api.dig("metadata", "name")
    assert_equal "webhooks/#{name}-serving", api.dig("metadata", "annotations", "cert-manager.io/inject-ca-from")
    assert_equal({ "name" => name, "namespace" => "webhooks", "port" => 8443 }, api.dig("spec", "service"))
    binding = resource(resources, "ClusterRoleBinding", "#{name}:domain-solver")
    assert_equal({ "kind" => "ServiceAccount", "name" => "custom-controller", "namespace" => "controllers" }, binding.fetch("subjects").first)
    assert_equal name + ":domain-solver", binding.dig("roleRef", "name")
    role = resource(resources, "ClusterRole", "#{name}:domain-solver")
    assert_equal ["custom.example"], role.dig("rules", 0, "apiGroups")
    assert_includes role.dig("rules", 0, "resources"), "*"
    assert_includes role.dig("rules", 0, "verbs"), "create"
    assert_equal "kube-system", resource(resources, "RoleBinding", "#{name}:webhook-authentication-reader").dig("metadata", "namespace")
  end

  def test_cert_manager_service_account_follows_its_release_name
    resources = render("webhooks")
    binding = resource(resources, "ClusterRoleBinding", "test-release-certman-giga:domain-solver")
    assert_equal({ "kind" => "ServiceAccount", "name" => "cert-manager", "namespace" => "webhooks" }, binding.fetch("subjects").first)

    {
      "cert-manager" => "cert-manager",
      "certman" => "certman-cert-manager",
      "my-cert-manager" => "my-cert-manager",
      ("a" * 62) => ("a" * 62)
    }.each do |release_name, expected|
      resources = render("webhooks", "--set", "certManager.releaseName=#{release_name}",
        "--set", "certManager.serviceAccountNamespace=certman")
      binding = resource(resources, "ClusterRoleBinding", "test-release-certman-giga:domain-solver")
      assert_equal({ "kind" => "ServiceAccount", "name" => expected, "namespace" => "certman" }, binding.fetch("subjects").first)
    end
  end

  def test_cert_manager_service_account_override_takes_precedence
    resources = render("webhooks", "--set", "certManager.releaseName=certman",
      "--set", "certManager.serviceAccountName=custom-controller")
    binding = resource(resources, "ClusterRoleBinding", "test-release-certman-giga:domain-solver")
    assert_equal "custom-controller", binding.dig("subjects", 0, "name")
  end

  def test_existing_serving_secret_uses_direct_ca_injection
    resources = render("webhooks", "--set", "tls.create=false", "--set", "tls.secretName=existing-tls")
    assert_empty resources.select { |item| %w[Certificate Issuer].include?(item["kind"]) }
    api = resource(resources, "APIService")
    assert_equal "webhooks/existing-tls", api.dig("metadata", "annotations", "cert-manager.io/inject-ca-from-secret")
    refute api.dig("metadata", "annotations").key?("cert-manager.io/inject-ca-from")
  end
end
