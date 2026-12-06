import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Code, Eye, Mail, Pencil, RotateCcw, Send } from "lucide-react"
import { useState } from "react"
import { showToast } from "@/components/toast"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Dialog, DialogBody, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { type TranslationKeys, useI18n } from "@/i18n"
import { admin } from "@/lib/api"

// Headings for the groups the server puts each email in.
const GROUP_TITLE: Record<string, TranslationKeys> = {
  licenses: "settings.templateGroupLicenses",
  billing: "settings.templateGroupBilling",
  account: "settings.templateGroupAccount",
}

// Label for each email (a translation key). The list of emails, their
// group, variables and order come from the server (service.emailTemplates),
// so an email added there is listed in its group, under its key, even
// before it has a label here.
// fallbackNote: trials that move, or will move, to their plan's fallback
// plan get this email too, so a customised copy should name it with
// {{.FallbackPlan}}; the key of the note that says so.
const TEMPLATE_META: Record<string, { label: TranslationKeys; fallbackNote?: TranslationKeys }> = {
  license_created: { label: "settings.templateLabel.license_created" },
  license_expiring: {
    label: "settings.templateLabel.license_expiring",
    fallbackNote: "settings.templateFallbackNoteExpiring",
  },
  updates_ending: { label: "settings.templateLabel.updates_ending" },
  license_expired: { label: "settings.templateLabel.license_expired" },
  trial_expired: {
    label: "settings.templateLabel.trial_expired",
    fallbackNote: "settings.templateFallbackNoteExpired",
  },
  license_suspended: { label: "settings.templateLabel.license_suspended" },
  quota_warning: { label: "settings.templateLabel.quota_warning" },
  seat_invite: { label: "settings.templateLabel.seat_invite" },
  trial_ending: { label: "settings.templateLabel.trial_ending" },
  renewal_reminder: { label: "settings.templateLabel.renewal_reminder" },
  plan_changed: { label: "settings.templateLabel.plan_changed" },
  subscription_canceled: { label: "settings.templateLabel.subscription_canceled" },
  payment_failed: { label: "settings.templateLabel.payment_failed" },
  dunning_second: { label: "settings.templateLabel.dunning_second" },
  dunning_final: { label: "settings.templateLabel.dunning_final" },
  payment_action_required: { label: "settings.templateLabel.payment_action_required" },
  payment_recovered: { label: "settings.templateLabel.payment_recovered" },
  welcome: { label: "settings.templateLabel.welcome" },
  login_code: { label: "settings.templateLabel.login_code" },
  desktop_signin: { label: "settings.templateLabel.desktop_signin" },
  admin_invite: { label: "settings.templateLabel.admin_invite" },
}

export default function EmailTemplatesManager() {
  const { t } = useI18n()
  const labelOf = (key: string) => (TEMPLATE_META[key] ? t(TEMPLATE_META[key].label) : key)
  const qc = useQueryClient()
  const [editing, setEditing] = useState<string | null>(null)
  const [editValue, setEditValue] = useState("")
  const [editSubject, setEditSubject] = useState("")
  const [previewing, setPreviewing] = useState<string | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ["admin", "email-templates"],
    queryFn: admin.getEmailTemplates,
  })

  const saveMut = useMutation({
    // Only what was edited is sent, so changing the subject does not
    // re-save (and re-validate) a body saved under older rules. A body or
    // subject equal to the default is stored empty, so the email keeps
    // following the default if a later version changes it.
    mutationFn: (params: { key: string; value: string; subject: string }) => {
      const tmpl = templates[params.key]
      const changes: Record<string, string> = {}
      if (params.value !== (tmpl?.custom || tmpl?.default || "")) {
        changes[`email_template_${params.key}`] =
          params.value.trim() === (tmpl?.default || "").trim() ? "" : params.value
      }
      const subject = params.subject.trim()
      if (subject !== (tmpl?.subject_custom || tmpl?.subject_default || "")) {
        changes[`email_subject_${params.key}`] = subject === (tmpl?.subject_default || "") ? "" : subject
      }
      return Object.keys(changes).length ? admin.updateSettings(changes) : Promise.resolve(null)
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["admin", "email-templates"] })
      setEditing(null)
    },
    onError: (e: Error) => showToast(e.message, "error"),
  })

  // confirmReset holds the template key pending revert. Reset
  // discards the admin's custom HTML and falls back to the bundled
  // default — non-recoverable without an external backup. The
  // AlertDialog stops a misclick from wiping work.
  const [confirmReset, setConfirmReset] = useState<string | null>(null)
  const resetMut = useMutation({
    mutationFn: (key: string) => admin.updateSettings({ [`email_template_${key}`]: "", [`email_subject_${key}`]: "" }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["admin", "email-templates"] })
      setConfirmReset(null)
    },
    onError: (e: Error) => showToast(e.message, "error"),
  })

  const templates = data?.templates || {}
  const order = data?.order || []
  const variablesOf = (key: string) => templates[key]?.variables || []
  const groupOf = (key: string) => templates[key]?.group || ""

  const startEdit = (key: string) => {
    const tmpl = templates[key]
    setEditValue(tmpl?.custom || tmpl?.default || "")
    setEditSubject(tmpl?.subject_custom || tmpl?.subject_default || "")
    setEditing(key)
  }

  // Previews come from the server, so they show exactly what is sent:
  // subject, layout and attribution, with sample data. In the editor the
  // preview is of the draft, before it is saved.
  const [preview, setPreview] = useState<{ subject: string; html: string } | null>(null)
  const previewMut = useMutation({
    mutationFn: (p: { key: string; template?: string; subject?: string }) =>
      admin.previewEmailTemplate(p.key, p.template, p.subject),
    onSuccess: (r) => setPreview(r),
    onError: (e: Error) => {
      setPreviewing(null)
      showToast(e.message, "error")
    },
  })
  const sendTestMut = useMutation({
    mutationFn: (p: { key: string; template?: string; subject?: string }) =>
      admin.sendTemplateTest(p.key, p.template, p.subject),
    onSuccess: (r) => showToast(t("settings.testEmailSentTo", { email: r.to }), "success"),
    onError: (e: Error) => showToast(e.message, "error"),
  })

  const openPreview = (key: string, draft?: { template: string; subject: string }) => {
    setPreview(null)
    setPreviewing(key)
    previewMut.mutate({ key, template: draft?.template, subject: draft?.subject })
  }

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-base flex items-center gap-2">
            <Mail className="h-4 w-4" />
            {t("settings.emailTemplates")}
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-2">
          <p className="text-sm text-muted-foreground mb-4">{t("settings.templateDesc")}</p>

          {isLoading ? (
            <div className="h-32 bg-muted rounded-lg animate-pulse" />
          ) : (
            <div className="space-y-2">
              {order.map((key, i) => {
                const meta = TEMPLATE_META[key]
                const tmpl = templates[key]
                const isCustomized = !!tmpl?.custom || !!tmpl?.subject_custom
                const newGroup = i === 0 || groupOf(order[i - 1]) !== groupOf(key)

                return (
                  <div key={key}>
                    {newGroup && (
                      <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground pt-3 pb-1">
                        {groupOf(key) in GROUP_TITLE ? t(GROUP_TITLE[groupOf(key)]) : groupOf(key)}
                      </h3>
                    )}
                    <div className="flex items-center justify-between p-3 border rounded-lg">
                      <div className="flex items-center gap-3">
                        <Code className="h-4 w-4 text-muted-foreground" />
                        <div>
                          <span className="text-sm font-medium">{labelOf(key)}</span>
                          {isCustomized && (
                            <Badge variant="secondary" className="ml-2 text-xs">
                              {t("settings.templateCustomized")}
                            </Badge>
                          )}
                          <div className="text-xs text-muted-foreground mt-0.5">
                            {variablesOf(key)
                              .map((v) => `{{.${v}}}`)
                              .join(", ")}
                          </div>
                          {!!tmpl?.custom && meta?.fallbackNote && !tmpl.custom.includes(".FallbackPlan") && (
                            <div className="text-xs text-amber-700 dark:text-amber-400 mt-0.5">
                              {t(meta.fallbackNote)}
                            </div>
                          )}
                        </div>
                      </div>
                      <div className="flex items-center gap-1">
                        <Button
                          variant="ghost"
                          size="icon"
                          className="h-8 w-8"
                          onClick={() => openPreview(key)}
                          title={t("settings.templatePreview")}
                        >
                          <Eye className="h-4 w-4" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon"
                          className="h-8 w-8"
                          disabled={sendTestMut.isPending}
                          onClick={() => sendTestMut.mutate({ key })}
                          title={t("settings.sendTestEmailToMe")}
                          aria-label={t("settings.sendTestEmailToMe")}
                        >
                          <Send className="h-4 w-4" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon"
                          className="h-8 w-8"
                          onClick={() => startEdit(key)}
                          title={t("settings.editTemplate")}
                        >
                          <Pencil className="h-4 w-4" />
                        </Button>
                        {isCustomized && (
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8 text-orange-600"
                            onClick={() => setConfirmReset(key)}
                            title={t("settings.resetTemplate")}
                            disabled={resetMut.isPending && resetMut.variables === key}
                          >
                            <RotateCcw className="h-4 w-4" />
                          </Button>
                        )}
                      </div>
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Edit Dialog */}
      <Dialog open={!!editing} onOpenChange={(open) => !open && setEditing(null)}>
        <DialogContent className="max-w-3xl">
          <DialogHeader>
            <DialogTitle>
              {t("settings.editTemplate")}: {editing && labelOf(editing)}
            </DialogTitle>
          </DialogHeader>
          <DialogBody>
            <div className="space-y-3">
              <div className="text-xs text-muted-foreground">
                {t("settings.templateVariables")}:{" "}
                {editing &&
                  variablesOf(editing)
                    .map((v) => `{{.${v}}}`)
                    .join(", ")}
              </div>
              <label className="block text-xs font-medium" htmlFor="email-template-subject">
                {t("settings.templateSubject")}
              </label>
              <input
                id="email-template-subject"
                className="w-full font-mono text-xs p-2 border rounded-lg bg-muted/50 focus:outline-none focus:ring-2 focus:ring-primary"
                value={editSubject}
                maxLength={300}
                onChange={(e) => setEditSubject(e.target.value.replace(/[\r\n]+/g, " "))}
              />
              {editing && TEMPLATE_META[editing]?.fallbackNote && !editValue.includes(".FallbackPlan") && (
                <div className="text-xs text-amber-700 dark:text-amber-400">
                  {t(TEMPLATE_META[editing].fallbackNote as TranslationKeys)}
                </div>
              )}
              <textarea
                className="w-full h-64 font-mono text-xs p-3 border rounded-lg bg-muted/50 resize-y focus:outline-none focus:ring-2 focus:ring-primary"
                value={editValue}
                onChange={(e) => setEditValue(e.target.value)}
              />
              <div className="flex justify-end gap-2">
                <Button
                  variant="outline"
                  onClick={() => editing && openPreview(editing, { template: editValue, subject: editSubject })}
                >
                  {t("settings.templatePreview")}
                </Button>
                <Button
                  variant="outline"
                  disabled={sendTestMut.isPending}
                  onClick={() =>
                    editing && sendTestMut.mutate({ key: editing, template: editValue, subject: editSubject })
                  }
                >
                  {t("settings.sendTestEmailToMe")}
                </Button>
                <Button variant="outline" onClick={() => setEditing(null)}>
                  {t("common.cancel")}
                </Button>
                <Button
                  onClick={() => editing && saveMut.mutate({ key: editing, value: editValue, subject: editSubject })}
                  disabled={saveMut.isPending}
                >
                  {saveMut.isPending ? t("common.loading") : t("common.save")}
                </Button>
              </div>
            </div>
          </DialogBody>
        </DialogContent>
      </Dialog>

      {/* Preview Dialog — uses sandboxed iframe for safe HTML rendering */}
      <Dialog open={!!previewing} onOpenChange={(open) => !open && setPreviewing(null)}>
        <DialogContent className="max-w-2xl h-[min(760px,85vh)]">
          <DialogHeader>
            <DialogTitle>
              {t("settings.templatePreview")}: {previewing && labelOf(previewing)}
            </DialogTitle>
          </DialogHeader>
          <DialogBody>
            {previewing &&
              (preview ? (
                <div className="space-y-2">
                  <p className="text-sm">
                    <span className="text-muted-foreground">{t("settings.templateSubject")}:</span> {preview.subject}
                  </p>
                  <iframe
                    title="Email Preview"
                    sandbox=""
                    srcDoc={preview.html}
                    className="w-full h-[28rem] border rounded-lg bg-white"
                  />
                </div>
              ) : (
                <div className="h-96 animate-pulse bg-muted rounded-lg" />
              ))}
          </DialogBody>
        </DialogContent>
      </Dialog>

      <AlertDialog open={!!confirmReset} onOpenChange={() => setConfirmReset(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t("settings.resetTemplateTitle", {
                template: (confirmReset && labelOf(confirmReset)) || "",
              })}
            </AlertDialogTitle>
            <AlertDialogDescription>{t("settings.resetTemplateDesc")}</AlertDialogDescription>
          </AlertDialogHeader>
          <div className="flex justify-end gap-2">
            <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-white hover:bg-destructive/90"
              onClick={() => confirmReset && resetMut.mutate(confirmReset)}
            >
              {t("settings.resetTemplate")}
            </AlertDialogAction>
          </div>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
