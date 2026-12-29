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

  def resource(resources, kind)
    matches = resources.select { |item| item["kind"] == kind }
    assert_equal 1, matches.length, "expected exactly one #{kind}"
    matches.first
  end

  def assert_namespaces(resources, release_namespace, cluster_namespace, account_name)
    %w[Deployment Service ServiceAccount ConfigMap].each do |kind|
      assert_equal release_namespace, resource(resources, kind).dig("metadata", "namespace")
    end
    %w[Role RoleBinding].each do |kind|
      assert_equal cluster_namespace, resource(resources, kind).dig("metadata", "namespace")
    end
    %w[RoleBinding ClusterRoleBinding].each do |kind|
      subject = resource(resources, kind).fetch("subjects").first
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
end
