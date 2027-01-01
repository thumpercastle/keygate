import { createContext, type ReactNode, useContext, useEffect, useRef, useState } from "react"
import { showToast } from "@/components/toast"
import { auth, ServiceUnavailableError } from "@/lib/api"

interface AuthUser {
  id: string
  email: string
  name: string
  avatar_url: string
  is_admin: boolean
  role: string // "owner" | "admin" | "user"
}

interface AuthContextType {
  user: AuthUser | null
  loading: boolean
  // The server could not be reached to confirm the session. Not a
  // sign-out: show a retry screen, never the login redirect.
  unavailable: boolean
  logout: () => Promise<boolean> // false: still signed in
  refetch: () => Promise<void>
}

const AuthContext = createContext<AuthContextType>({
  user: null,
  loading: true,
  unavailable: false,
  logout: async () => false,
  refetch: async () => {},
})

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null)
  const [loading, setLoading] = useState(true)
  const [unavailable, setUnavailable] = useState(false)
  const retryTimer = useRef<number | undefined>(undefined)
  const attempt = useRef(0)

  const fetchUser = async () => {
    window.clearTimeout(retryTimer.current)
    try {
      const u = await auth.me()
      setUser({ ...u, role: u.role || "user" })
      setUnavailable(false)
      attempt.current = 0
    } catch (e) {
      if (e instanceof ServiceUnavailableError) {
        // Keep whoever was signed in; try again with backoff
        // (2s, 4s, 8s, 16s, then every 30s) until the server answers.
        setUnavailable(true)
        const delay = Math.min(30_000, 2_000 * 2 ** attempt.current)
        attempt.current += 1
        retryTimer.current = window.setTimeout(fetchUser, delay)
      } else {
        setUser(null)
        setUnavailable(false)
        attempt.current = 0
      }
    } finally {
      setLoading(false)
    }
  }

  // biome-ignore lint/correctness/useExhaustiveDependencies: intentionally run only on mount
  useEffect(() => {
    fetchUser()
    // Coming back online is the moment a retry is most likely to work.
    const onOnline = () => {
      if (attempt.current > 0) fetchUser()
    }
    window.addEventListener("online", onOnline)
    return () => {
      window.removeEventListener("online", onOnline)
      window.clearTimeout(retryTimer.current)
    }
  }, [])

  // The server refuses a logout it could not carry out (the refresh
  // token still stands), and the user stays signed in: tell them, or the
  // menu item looks broken.
  const logout = async (): Promise<boolean> => {
    try {
      await auth.logout()
    } catch (e) {
      // Only a 5xx or a network failure means the refresh token may
      // still stand. A 401 that could not be renewed means the session
      // is already gone: that is the logout done (and the request layer
      // is already on its way to /login).
      if (e instanceof ServiceUnavailableError) {
        showToast(e.message, "error")
        return false
      }
    }
    setUser(null)
    return true
  }

  return (
    <AuthContext.Provider value={{ user, loading, unavailable, logout, refetch: fetchUser }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  return useContext(AuthContext)
}
