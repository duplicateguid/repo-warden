/** git reports this as the branch name of a detached HEAD. */
const DETACHED_HEAD = 'HEAD';
/** `[user@]host:path`; the two-character minimum on the host skips Windows drive letters. */
const SCP_REMOTE = /^(?:[^@/]+@)?([^/:@]{2,}):(.+)$/;
const GIT_SUFFIX = /\.git$/;
const SSH_PROTOCOL = 'ssh:';
const HTTPS_PROTOCOL = 'https:';

function toUrl(value: string): URL | null {
  try {
    return new URL(value);
  } catch {
    return null;
  }
}

function parseRemote(remoteUrl: string): URL | null {
  if (remoteUrl.includes('://')) return toUrl(remoteUrl);
  const scp = SCP_REMOTE.exec(remoteUrl);
  return scp ? toUrl(`ssh://${scp[1]}/${scp[2].replace(/^\/+/, '')}`) : null;
}

/** An ssh port says nothing about where the web pages are served, so only https keeps its port. */
function webHost(remote: URL): string {
  if (remote.protocol === HTTPS_PROTOCOL) return remote.host;
  return remote.protocol === SSH_PROTOCOL ? remote.hostname : '';
}

function repoPath(remote: URL): string {
  const path = remote.pathname.replace(/^\/+|\/+$/g, '').replace(GIT_SUFFIX, '');
  return path.includes('/') ? path : '';
}

/**
 * The web page of `branch` on the host of `remoteUrl`, in GitHub's `/tree/` form,
 * or null when no https link can be built. Credentials in the remote are dropped.
 */
export function branchWebUrl(remoteUrl: string, branch: string): string | null {
  if (!branch || branch === DETACHED_HEAD) return null;
  const remote = parseRemote(remoteUrl.trim());
  if (!remote) return null;
  const host = webHost(remote);
  const path = repoPath(remote);
  if (!host || !path) return null;
  const ref = branch.split('/').map(encodeURIComponent).join('/');
  return toUrl(`${HTTPS_PROTOCOL}//${host}/${path}/tree/${ref}`)?.href ?? null;
}
