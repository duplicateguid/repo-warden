// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { branchWebUrl } from './branchWebUrl';

const MAIN = 'main';
const MAIN_PAGE = 'https://github.com/o/r/tree/main';
const SCP_REMOTE = 'git@github.com:o/r.git';

describe('branchWebUrl', () => {
  it.each([
    ['scp-style', SCP_REMOTE, MAIN_PAGE],
    ['scp-style without a user', 'github.com:o/r.git', MAIN_PAGE],
    ['scp-style with an absolute path', 'git@github.com:/o/r.git', MAIN_PAGE],
    ['ssh', 'ssh://git@github.com/o/r.git', MAIN_PAGE],
    ['ssh with a port', 'ssh://git@github.com:2222/o/r.git', MAIN_PAGE],
    ['https', 'https://github.com/o/r.git', MAIN_PAGE],
    ['https without the suffix', 'https://github.com/o/r/', MAIN_PAGE],
    ['https with a token', 'https://ghp_secret@github.com/o/r.git', MAIN_PAGE],
    ['https with user and password', 'https://user:secret@github.com/o/r.git', MAIN_PAGE],
    ['https with a port', 'https://git.example.com:8443/o/r.git', 'https://git.example.com:8443/o/r/tree/main'],
    ['nested groups', 'git@gitlab.com:group/sub/r.git', 'https://gitlab.com/group/sub/r/tree/main'],
    ['surrounding whitespace', `  ${SCP_REMOTE}\n`, MAIN_PAGE],
  ])('links a %s remote', (_name, remote, expected) => {
    expect(branchWebUrl(remote, MAIN)).toBe(expected);
  });

  it.each([
    ['feature/a/b', 'https://github.com/o/r/tree/feature/a/b'],
    ['fix/#12 50%?', 'https://github.com/o/r/tree/fix/%2312%2050%25%3F'],
  ])('encodes each segment of branch %s', (branch, expected) => {
    expect(branchWebUrl(SCP_REMOTE, branch)).toBe(expected);
  });

  it.each([
    ['no remote', ''],
    ['a local path', '/srv/git/r.git'],
    ['a relative path', '../r'],
    ['a Windows path', 'C:/git/o/r'],
    ['a file remote', 'file:///srv/git/r.git'],
    ['a git remote', 'git://github.com/o/r.git'],
    ['an http remote', 'http://github.com/o/r.git'],
    ['a remote without an owner', 'git@github.com:r.git'],
    ['a remote without a host', 'ssh:///o/r.git'],
    ['a malformed URL', 'https://'],
    ['a host that is not valid in a web address', 'git@bad host:o/r.git'],
  ])('returns nothing for %s', (_name, remote) => {
    expect(branchWebUrl(remote, MAIN)).toBeNull();
  });

  it.each(['', 'HEAD'])('returns nothing for branch "%s"', (branch) => {
    expect(branchWebUrl(SCP_REMOTE, branch)).toBeNull();
  });
});
