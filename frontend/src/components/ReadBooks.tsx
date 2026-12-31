import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { ArchivedBook, Book, Rating } from "../types";
import { apiFetch } from "../api";
import { BookCard } from "./BookCard";
import { Markdown } from "./Markdown";
import { PencilIcon, TrashIcon, StarIcon, XIcon } from "./Icons";

const MAX_REVIEW_LENGTH = 10000;
const STARS = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10];

const buttonClass =
  "inline-flex items-center gap-1 rounded-md px-2 py-2.5 text-sm text-stone-600 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2";

/**
 * The books the club has read, with ratings, and the reminder to rate them.
 */
export function ReadBooks({ apiBase }: { apiBase: string }) {
  const { t } = useTranslation();
  const [expandedId, setExpandedId] = useState<number | null>(null);
  const [ratingId, setRatingId] = useState<number | null>(null);
  const [dismissed, setDismissed] = useState(false);

  const { data: books = [] } = useQuery<ArchivedBook[]>({
    queryKey: ["archive"],
    queryFn: async () => {
      const res = await apiFetch(`${apiBase}/archive`);
      if (!res.ok) throw new Error("Failed to fetch archive");
      return res.json();
    },
  });

  // The server counts every answer as one showing of the reminder, so ask
  // only once per visit.
  const { data: reminders = [] } = useQuery<Book[]>({
    queryKey: ["rating-reminders"],
    queryFn: async () => {
      const res = await apiFetch(`${apiBase}/rating-reminders`, {
        method: "POST",
      });
      if (!res.ok) throw new Error("Failed to fetch reminders");
      return res.json();
    },
    staleTime: Infinity,
    gcTime: Infinity,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    retry: false,
  });

  const unrated = reminders.filter((r) =>
    books.some((b) => b.id === r.id && !b.my_rating),
  );

  const startRating = (id: number) => {
    setRatingId(id);
    // Wait for the form to exist.
    requestAnimationFrame(() =>
      document
        .getElementById(`read-book-${id}`)
        ?.scrollIntoView({ behavior: "smooth", block: "center" }),
    );
  };

  if (books.length === 0) return null;

  return (
    <>
      {!dismissed && unrated.length > 0 && (
        // Shown under the header, although it lives here.
        <aside
          data-testid="rating-reminder"
          className="-order-1 mt-6 rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-stone-700"
        >
          <div className="flex items-start justify-between gap-2">
            <p>{t("archive.reminder")}</p>
            <button
              onClick={() => setDismissed(true)}
              aria-label={t("archive.dismiss")}
              className={buttonClass}
            >
              <XIcon />
            </button>
          </div>
          <ul>
            {unrated.map((b) => (
              <li key={b.id}>
                <button
                  onClick={() => startRating(b.id)}
                  className={`${buttonClass} font-medium underline`}
                >
                  {t("archive.rateNamed", { title: b.title })}
                </button>
              </li>
            ))}
          </ul>
        </aside>
      )}

      <section className="mt-8">
        <h2 className="text-lg font-semibold">{t("archive.heading")}</h2>
        <ul className="mt-3 divide-y divide-stone-200 rounded-lg border border-stone-200 bg-white">
          {books.map((book) => (
            <li key={book.id} id={`read-book-${book.id}`} className="px-4 py-3">
              <BookCard
                book={book}
                expanded={expandedId === book.id}
                onToggle={() =>
                  setExpandedId(expandedId === book.id ? null : book.id)
                }
              />
              {book.votes.length > 0 && <VoteHistory book={book} />}
              <BookRating
                apiBase={apiBase}
                book={book}
                editing={ratingId === book.id}
                onEdit={() => setRatingId(book.id)}
                onClose={() => setRatingId(null)}
              />
            </li>
          ))}
        </ul>
      </section>
    </>
  );
}

function VoteHistory({ book }: { book: ArchivedBook }) {
  const { t } = useTranslation();
  return (
    <details className="mt-2 text-xs text-stone-500">
      <summary className="cursor-pointer">
        {t("archive.voteHistory", { score: book.score.toFixed(2) })}
      </summary>
      <ul className="mt-1 space-y-0.5">
        {book.votes.map((v) => (
          <li key={v.participant_name} className="flex justify-between">
            <span>{v.participant_name}</span>
            <span>{t("voting.creditsCount", { count: v.credits })}</span>
          </li>
        ))}
      </ul>
    </details>
  );
}

function BookRating({
  apiBase,
  book,
  editing,
  onEdit,
  onClose,
}: {
  apiBase: string;
  book: ArchivedBook;
  editing: boolean;
  onEdit: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const mine = book.my_rating;
  const url = `${apiBase}/books/${book.id}/rating`;

  const remove = useMutation({
    mutationFn: async () => {
      const res = await apiFetch(url, { method: "DELETE" });
      if (!res.ok) throw new Error(t("archive.failed"));
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["archive"] }),
  });

  const handleDelete = () => {
    const message = mine?.review
      ? t("archive.confirmDeleteReview", { title: book.title })
      : t("archive.confirmDeleteRating", { title: book.title });
    if (window.confirm(message)) remove.mutate();
  };

  if (editing) {
    return (
      <RatingForm
        url={url}
        title={book.title}
        rating={mine}
        onClose={onClose}
      />
    );
  }

  if (!mine) {
    return (
      <div className="mt-2">
        <p className="text-sm text-stone-500">{t("archive.rateToSee")}</p>
        <button
          onClick={onEdit}
          aria-label={t("archive.rateNamed", { title: book.title })}
          className={`${buttonClass} -mx-2 font-medium`}
        >
          <StarIcon /> {t("archive.rate")}
        </button>
      </div>
    );
  }

  return (
    <div className="mt-2">
      <p className="text-sm font-medium">
        {t("archive.yourRating", { stars: mine.stars })}
      </p>
      <Review text={mine.review} />
      <div className="-mx-2 flex flex-wrap">
        <button
          onClick={onEdit}
          aria-label={t("archive.editNamed", { title: book.title })}
          className={buttonClass}
        >
          <PencilIcon /> {t("common.edit")}
        </button>
        <button
          onClick={handleDelete}
          disabled={remove.isPending}
          aria-label={t("archive.deleteNamed", { title: book.title })}
          className={`${buttonClass} text-red-400 hover:bg-red-50`}
        >
          <TrashIcon /> {t("common.delete")}
        </button>
      </div>
      {remove.isError && (
        <p role="alert" className="text-sm text-red-600">
          {remove.error.message}
        </p>
      )}
      {book.ratings.length === 0 ? (
        <p className="text-sm text-stone-500">{t("archive.noOthers")}</p>
      ) : (
        <ul className="mt-1 space-y-2 border-l-2 border-stone-200 pl-3">
          {book.ratings.map((r) => (
            <li key={r.name}>
              <p className="text-sm text-stone-700">
                {t("archive.otherRating", { name: r.name, stars: r.stars })}
              </p>
              <Review text={r.review} />
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function Review({ text }: { text: string }) {
  if (!text) return null;
  return (
    <div className="text-sm text-stone-600">
      <Markdown text={text} />
    </div>
  );
}

function RatingForm({
  url,
  title,
  rating,
  onClose,
}: {
  url: string;
  title: string;
  rating: Rating | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [stars, setStars] = useState(rating?.stars ?? 0);
  const [review, setReview] = useState(rating?.review ?? "");

  const save = useMutation({
    mutationFn: async () => {
      const res = await apiFetch(url, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ stars, review }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || t("archive.failed"));
      }
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["archive"] });
      onClose();
    },
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (
      rating?.review &&
      !review.trim() &&
      !window.confirm(t("archive.confirmClearReview", { title }))
    ) {
      return;
    }
    save.mutate();
  };

  return (
    <form onSubmit={handleSubmit} className="mt-2 space-y-2">
      <fieldset>
        <legend className="text-sm text-stone-600">{t("archive.stars")}</legend>
        <div className="mt-1 flex flex-wrap gap-1">
          {STARS.map((n) => (
            <label
              key={n}
              className={`relative rounded-md border px-2.5 py-1.5 text-sm has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-stone-400 ${n <= stars ? "border-amber-400 bg-amber-100" : "border-stone-300"}`}
            >
              <input
                type="radio"
                name={`stars-${url}`}
                className="absolute inset-0 cursor-pointer appearance-none"
                checked={stars === n}
                onChange={() => setStars(n)}
                aria-label={t("archive.starsCount", { count: n })}
              />
              {n}
            </label>
          ))}
        </div>
      </fieldset>
      <textarea
        value={review}
        onChange={(e) => setReview(e.target.value)}
        maxLength={MAX_REVIEW_LENGTH}
        rows={4}
        aria-label={t("archive.review")}
        placeholder={t("archive.review")}
        className="w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-sm placeholder:text-stone-400 focus:border-stone-400 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
      />
      <p className="text-xs text-stone-400">{t("archive.markdownHint")}</p>
      <div className="flex gap-2">
        <button
          type="submit"
          disabled={!stars || save.isPending}
          className="rounded-lg bg-stone-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-stone-800 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2 disabled:opacity-50"
        >
          {t("common.save")}
        </button>
        <button type="button" onClick={onClose} className={buttonClass}>
          {t("common.cancel")}
        </button>
      </div>
      {save.isError && (
        <p role="alert" className="text-sm text-red-600">
          {save.error.message}
        </p>
      )}
    </form>
  );
}
