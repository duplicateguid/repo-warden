import { request } from './request';

export const clusterApi = {
  // Cluster health & management
  getClusterHealth(): Promise<import('../components/cluster/types').ClusterHealthResponse> {
    return request('/cluster/health');
  },

  getClusterPodProblems(): Promise<import('../components/cluster/types').ProblemPodsResponse> {
    return request('/cluster/pods/problems');
  },

  getClusterNodeResources(): Promise<import('../components/cluster/types').NodeResourcesResponse> {
    return request('/cluster/nodes/resources');
  },

  getClusterEvents(): Promise<import('../components/cluster/types').ClusterEventsResponse> {
    return request('/cluster/events');
  },

  getClusterCharts(): Promise<import('../components/cluster/types').ClusterChartsResponse> {
    return request('/cluster/charts');
  },

  getClusterHelmReleases(): Promise<import('../components/cluster/types').HelmReleasesResponse> {
    return request('/cluster/helm/releases');
  },

  getClusterDeployDrift(): Promise<import('../components/cluster/types').DeployDriftResponse> {
    return request('/cluster/deploys/drift');
  },
};
