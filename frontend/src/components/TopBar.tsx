import { LanguageSwitcher } from "./LanguageSwitcher";

/** The first line of every page: the app name and the language. */
export function TopBar({ title }: { title: string }) {
  return (
    <header className="mx-auto flex max-w-2xl items-center justify-between gap-3 px-4 pt-4 sm:pt-8">
      <h1 className="min-w-0 text-2xl font-bold tracking-tight">{title}</h1>
      <LanguageSwitcher />
    </header>
  );
}
