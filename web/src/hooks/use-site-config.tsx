import { useQuery } from "@tanstack/react-query"
import { createContext, type ReactNode, useContext, useEffect, useMemo } from "react"
import { isLocale, useI18n } from "@/i18n"
import { site } from "@/lib/api"

interface SiteConfig {
  site_name: string
  brand_color: string
  logo_url: string
  favicon_url: string
  timezone: string
  language: string
  attribution_text: string
  attribution_url: string
  loading: boolean
}

const defaults: SiteConfig = {
  site_name: "Keygate",
  brand_color: "",
  logo_url: "",
  favicon_url: "",
  timezone: "UTC",
  language: "",
  attribution_text: "Powered by Keygate",
  attribution_url: "https://keygate.app",
  loading: true,
}

// The settings page invalidates this key on save, so a new name, logo
// or colour shows at once instead of on the next reload.
export const SITE_CONFIG_KEY = ["site", "config"] as const

const SiteConfigContext = createContext<SiteConfig>(defaults)

export function SiteConfigProvider({ children }: { children: ReactNode }) {
  const { setSiteDefault } = useI18n()
  const { data, isPending } = useQuery({
    queryKey: SITE_CONFIG_KEY,
    queryFn: site.config,
    staleTime: Number.POSITIVE_INFINITY,
    retry: false,
  })

  const config = useMemo<SiteConfig>(
    () => ({
      site_name: data?.site_name || defaults.site_name,
      brand_color: data?.brand_color || "",
      logo_url: data?.logo_url || "",
      favicon_url: data?.favicon_url || data?.logo_url || "",
      timezone: data?.timezone || defaults.timezone,
      language: data?.language || "",
      attribution_text: data?.attribution_text || defaults.attribution_text,
      attribution_url: data?.attribution_url || defaults.attribution_url,
      loading: isPending,
    }),
    [data, isPending],
  )

  useEffect(() => {
    if (!data) return
    // Dynamic favicon: the operator's favicon, else the logo. index.html
    // declares multiple <link rel="icon"> variants and browsers pick
    // their favorite (often the sizes="32x32" one), so rewriting only
    // the first link never visibly changed the tab icon — update them
    // all. Removed in settings, the bundled icon comes back.
    document.querySelectorAll<HTMLLinkElement>("link[rel~='icon']").forEach((link) => {
      link.href = data.favicon_url || data.logo_url || "/favicon.svg"
    })
    const root = document.documentElement.style
    if (data.brand_color) {
      root.setProperty("--color-primary", data.brand_color)
      root.setProperty("--color-ring", data.brand_color)
    } else {
      root.removeProperty("--color-primary")
      root.removeProperty("--color-ring")
    }
    if (data.font_stylesheet_url && !document.getElementById("site-font-stylesheet")) {
      const link = document.createElement("link")
      link.id = "site-font-stylesheet"
      link.rel = "stylesheet"
      link.href = data.font_stylesheet_url
      document.head.appendChild(link)
    }
    if (data.font_family) {
      root.setProperty("--font-sans", data.font_family)
    }
    // Theme tokens restyle the whole interface: one CSS custom property
    // per line, validated by the server when saved.
    for (const line of (data.theme_tokens || "").split("\n")) {
      const m = line.match(/^\s*(--[a-z0-9-]+)\s*:\s*(.+?);?\s*$/)
      if (m) root.setProperty(m[1], m[2])
    }
    document.title = data.site_name || defaults.site_name
  }, [data])

  // The site's default language, for a visitor who has not picked one.
  // Applied to the page now, not just stored for the next load.
  // Not saved as the visitor's choice, so a later change reaches them.
  const loaded = data !== undefined
  const language = data?.language
  useEffect(() => {
    if (loaded) setSiteDefault(isLocale(language) ? language : undefined)
  }, [loaded, language, setSiteDefault])

  return <SiteConfigContext.Provider value={config}>{children}</SiteConfigContext.Provider>
}

export function useSiteConfig() {
  return useContext(SiteConfigContext)
}
