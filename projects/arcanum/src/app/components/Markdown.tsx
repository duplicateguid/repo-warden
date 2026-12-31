import ReactMarkdown, { type Components } from 'react-markdown';
import remarkGfm from 'remark-gfm';

const WEB_LINK = /^https?:\/\//i;

/**
 * For text from a repository: nothing is loaded for showing it, so an image is
 * its description, and only a web address is a link, which opens a new tab.
 * Raw HTML is never run either way, since react-markdown does not parse it.
 */
const UNTRUSTED: Components = {
  img: ({ alt }) => <span>[image{alt ? `: ${alt}` : ''}]</span>,
  a: ({ href, children }) =>
    href && WEB_LINK.test(href) ? (
      <a href={href} title={href} target="_blank" rel="noopener noreferrer">
        {children}
      </a>
    ) : (
      <span title={href}>{children}</span>
    ),
};

export function Markdown({ children, untrusted = false }: Readonly<{ children: string; untrusted?: boolean }>) {
  return (
    <div className="space-y-3 text-sm leading-relaxed text-[var(--arc-text-secondary)] [&_a]:text-[var(--arc-accent-cyan)] [&_a]:underline [&_code]:rounded-sm [&_code]:bg-[var(--arc-bg-alt)] [&_code]:px-1 [&_code]:py-0.5 [&_h1]:text-lg [&_h1]:font-semibold [&_h1]:text-[var(--arc-text-primary)] [&_h2]:mt-5 [&_h2]:text-base [&_h2]:font-semibold [&_h2]:text-[var(--arc-text-primary)] [&_h3]:mt-4 [&_h3]:font-semibold [&_h3]:text-[var(--arc-text-primary)] [&_li]:ml-5 [&_ol]:list-decimal [&_ol]:space-y-1 [&_pre]:overflow-x-auto [&_pre]:rounded-md [&_pre]:bg-[var(--arc-bg-alt)] [&_pre]:p-3 [&_pre_code]:p-0 [&_ul]:list-disc [&_ul]:space-y-1">
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={untrusted ? UNTRUSTED : undefined}>
        {children}
      </ReactMarkdown>
    </div>
  );
}
