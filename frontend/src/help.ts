/** Short explanations behind the "?" buttons, by topic. */
export const HELP = {
  phases: {
    title: "Phases",
    text: "A round has three phases. Nominating: members nominate books and can already vote. Voting: nominations are frozen and members distribute their credits. Revealed: everyone sees the results. The admin changes the phase, or it changes automatically at a deadline.",
  },
  nominations: {
    title: "Nominations",
    text: "Each member nominates one book per round. A new nomination replaces your old one: the old book goes to the backlog and its votes are removed. You can change your nomination only in the nominating phase.",
  },
  voting: {
    title: "Quadratic voting",
    text: "Spread your credits over the books. A book gets the square root of your credits as votes: 1 credit gives 1 vote, 4 credits give 2 votes, 9 credits give 3 votes. Each extra vote for the same book costs more, so you can show how much you care, but nobody can decide alone. The book with the most votes wins.",
  },
  backlog: {
    title: "Backlog",
    text: "The backlog is the shared list of books for later rounds. Anyone can add, edit or delete books here. In the nominating phase you can nominate a book from the backlog.",
  },
  login: {
    title: "Login",
    text: "You can log in with a password, with a link sent to your email address, or with both. Set at least one, so that nobody else can log in as you. Only you and the admins can see your email address.",
  },
} as const;
