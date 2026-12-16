import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "../api";
import { useTranslation } from "react-i18next";
import { notificationLabel } from "../notifications";

interface Pref {
  kind: string;
  enabled: boolean;
}

/** Turn each kind of reminder email on or off. */
export function NotificationSettings({ apiBase }: { apiBase: string }) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const { data: prefs = [] } = useQuery<Pref[]>({
    queryKey: ["notifications"],
    queryFn: async () => {
      const res = await apiFetch(`${apiBase}/notifications`);
      if (!res.ok) throw new Error("Failed to fetch email settings");
      return res.json();
    },
  });
  const save = useMutation({
    mutationFn: async (p: Pref) => {
      const res = await apiFetch(`${apiBase}/notifications`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(p),
      });
      if (!res.ok) throw new Error("Failed to save email settings");
    },
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["notifications"] }),
  });

  return (
    <fieldset className="mt-4">
      <legend className="text-sm font-semibold">{t("account.emails")}</legend>
      <div className="mt-2 space-y-1">
        {prefs.map((p) => (
          <label
            key={p.kind}
            className="flex items-start gap-2 text-sm text-stone-600"
          >
            <input
              type="checkbox"
              className="mt-0.5"
              checked={p.enabled}
              disabled={save.isPending}
              onChange={(e) =>
                save.mutate({ kind: p.kind, enabled: e.target.checked })
              }
            />
            {notificationLabel(t, p.kind)}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
