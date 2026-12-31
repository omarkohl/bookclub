import ReactMarkdown, { type Components } from "react-markdown";
import remarkBreaks from "remark-breaks";

function Heading({ children }: { children?: React.ReactNode }) {
  return <p className="font-semibold">{children}</p>;
}

const components: Components = {
  // Members' headings must not become part of the page outline.
  h1: Heading,
  h2: Heading,
  h3: Heading,
  h4: Heading,
  h5: Heading,
  h6: Heading,
  // Images from other sites would let their owner track readers (and the
  // Content-Security-Policy blocks them): show the alternative text.
  img: ({ alt, src }) => <>{alt || src}</>,
  a: ({ href, children }) => (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className="text-blue-600 underline hover:text-blue-800"
      onClick={(e) => e.stopPropagation()}
    >
      {children}
    </a>
  ),
};

/**
 * Text written by members, as Markdown. Raw HTML is shown as text and unsafe
 * link targets are removed (the defaults of react-markdown).
 */
export function Markdown({ text }: { text: string }) {
  return (
    <div className="space-y-2 break-words [&_blockquote]:border-l-2 [&_blockquote]:border-stone-300 [&_blockquote]:pl-3 [&_code]:rounded [&_code]:bg-stone-100 [&_code]:px-1 [&_ol]:list-decimal [&_ol]:pl-5 [&_pre]:overflow-x-auto [&_ul]:list-disc [&_ul]:pl-5">
      <ReactMarkdown remarkPlugins={[remarkBreaks]} components={components}>
        {text}
      </ReactMarkdown>
    </div>
  );
}
