import { useState } from 'react'
import { Link, Outlet, useLocation } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Camera, Images, LogOut, Tag, Upload, Users } from 'lucide-react'
import { photosApi } from '@/api/photos'
import { useAuth } from '@/hooks/useAuth'
import { usePhotoEvents } from '@/hooks/usePhotoEvents'
import { UploadDropzone } from './UploadDropzone'
import { Button } from './ui/button'
import { cn } from '@/lib/utils'

export function Layout() {
  const { user, logout } = useAuth()
  const location = useLocation()
  const [uploadOpen, setUploadOpen] = useState(false)

  usePhotoEvents(Boolean(user))

  const { data } = useQuery({
    queryKey: ['photos', 'counts'],
    queryFn: () => photosApi.list({ status: 'needs_tagging', page: 1, limit: 1 }),
    enabled: Boolean(user),
    staleTime: 10_000,
  })
  const needsTaggingCount = data?.needs_tagging_count ?? 0

  const navItems = [
    { to: '/', label: 'Gallery', icon: Images },
    { to: '/tag', label: 'Tag Queue', icon: Tag, badge: needsTaggingCount },
    { to: '/people', label: 'People', icon: Users },
  ]

  return (
    <div className="min-h-screen bg-zinc-950 text-zinc-100">
      <header className="sticky top-0 z-30 border-b border-zinc-800/80 bg-zinc-950/85 backdrop-blur-md">
        <div className="mx-auto flex h-16 max-w-7xl items-center justify-between gap-4 px-4 sm:px-6">
          <div className="flex items-center gap-6">
            <Link to="/" className="flex items-center gap-2 font-semibold text-white">
              <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-indigo-500/20 text-indigo-400">
                <Camera className="h-4 w-4" />
              </div>
              <span className="hidden sm:inline">AI Photo Viewer</span>
            </Link>

            <nav className="flex items-center gap-1">
              {navItems.map(({ to, label, icon: Icon, badge }) => {
                const active = location.pathname === to
                return (
                  <Link
                    key={to}
                    to={to}
                    className={cn(
                      'flex items-center gap-2 rounded-lg px-3 py-2 text-sm font-medium transition-colors',
                      active
                        ? 'bg-zinc-800 text-white'
                        : 'text-zinc-400 hover:bg-zinc-900 hover:text-zinc-100',
                    )}
                  >
                    <Icon className="h-4 w-4" />
                    <span className="hidden md:inline">{label}</span>
                    {badge !== undefined && badge > 0 && (
                      <span className="rounded-full bg-amber-400 px-1.5 py-0.5 text-[11px] font-bold leading-none text-zinc-950">
                        {badge}
                      </span>
                    )}
                  </Link>
                )
              })}
            </nav>
          </div>

          <div className="flex items-center gap-3">
            <Button size="sm" onClick={() => setUploadOpen(true)}>
              <Upload className="h-4 w-4" />
              <span className="hidden sm:inline">Upload</span>
            </Button>
            <div className="flex items-center gap-2 border-l border-zinc-800 pl-3">
              <span className="hidden text-xs text-zinc-400 sm:inline">{user?.username}</span>
              <Button size="icon" variant="ghost" onClick={logout} aria-label="Logout">
                <LogOut className="h-4 w-4" />
              </Button>
            </div>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6">
        <Outlet />
      </main>

      <UploadDropzone open={uploadOpen} onOpenChange={setUploadOpen} />
    </div>
  )
}
