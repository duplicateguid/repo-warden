import { RepoCard, type Repository } from './RepoCard';
import { RepoCardTarot } from './RepoCardTarot';
import { useAppearance } from '../context/AppearanceContext';

/** Static, representative repo used purely to preview appearance/font settings. */
const SAMPLE_REPO: Repository = {
  id: '__sample__',
  name: 'arcanum',
  path: '/home/you/source/arcanum',
  branch: 'feature/font-preview',
  status: 'ahead',
  lastCommit: 'feat: live font preview',
  lastPull: '2m ago',
  ahead: 2,
  behind: 0,
  uncommittedChanges: 3,
  isGitHub: false,
  hasGolem: true,
  version: '0.38.0',
  remoteUrl: 'git@github.com:you/arcanum.git',
  remoteProtocol: 'ssh',
};

const noop = () => {};

/**
 * A non-interactive, always-visible sample repo card for the Appearance
 * settings, drawn in the chosen card style. It reuses the real card so font-family / size changes (applied to
 * the document root via the appearance context) are reflected live, giving the
 * user an at-a-glance preview while they tweak fonts. Handlers are no-ops and
 * `isGitHub` is false so it never triggers a pull-request network fetch.
 */
export function SampleRepoCard() {
  const { appearance } = useAppearance();
  const tarot = appearance.cardStyle === 'tarot';
  const Card = tarot ? RepoCardTarot : RepoCard;
  return (
    <div className={`pointer-events-none select-none w-full ${tarot ? 'max-w-[224px]' : 'max-w-[340px]'}`} aria-hidden="true">
      <Card
        repo={SAMPLE_REPO}
        index={0}
        ordinal={1}
        onAction={noop}
        moveRepo={noop}
        isDndEnabled={false}
      />
    </div>
  );
}
