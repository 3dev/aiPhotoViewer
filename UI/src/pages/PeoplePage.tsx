import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import * as AlertDialog from '@radix-ui/react-alert-dialog'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2, Pencil, Trash2, Users } from 'lucide-react'
import { toast } from 'sonner'
import { peopleApi } from '@/api/people'
import type { Person } from '@/types/api'
import { PeopleRenameDialog } from '@/components/PeopleRenameDialog'
import { Button } from '@/components/ui/button'

export function PeoplePage() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<Person | null>(null)
  const [pendingDelete, setPendingDelete] = useState<Person | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['people'],
    queryFn: () => peopleApi.list(),
  })

  const deleteMutation = useMutation({
    mutationFn: (person: Person) => peopleApi.delete(person.id),
    onSuccess: (_, person) => {
      queryClient.invalidateQueries({ queryKey: ['people'] })
      queryClient.invalidateQueries({ queryKey: ['photos'] })
      queryClient.invalidateQueries({ queryKey: ['search'] })
      toast.success(`Deleted "${person.display_name}"`)
      setPendingDelete(null)
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const people = data?.items ?? []

  if (isLoading) {
    return (
      <div className="flex items-center justify-center py-24 text-sm text-zinc-400">
        <Loader2 className="mr-2 h-5 w-5 animate-spin text-indigo-400" />
        Loading people…
      </div>
    )
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold text-white">People</h1>
        <p className="mt-1 text-sm text-zinc-400">
          Click a person to filter their photos, rename/merge them, or delete a tag across your library.
        </p>
      </div>

      {people.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-zinc-800 py-24 text-center">
          <Users className="mb-3 h-10 w-10 text-zinc-600" />
          <h2 className="text-base font-semibold text-white">No tagged people yet</h2>
          <p className="mt-1 text-xs text-zinc-400">
            Upload photos and name detected faces to build your People directory.
          </p>
        </div>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4">
          {people.map((person) => (
            <div
              key={person.id}
              onClick={() => navigate(`/?q=${encodeURIComponent(person.display_name)}`)}
              className="flex cursor-pointer items-center justify-between gap-2 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 transition-colors hover:border-indigo-500/50 hover:bg-zinc-900"
            >
              <div className="min-w-0">
                <p className="truncate font-medium text-white">{person.display_name}</p>
                <p className="text-xs text-zinc-400">
                  {person.photo_count} photo{person.photo_count === 1 ? '' : 's'}
                </p>
              </div>
              <div className="flex shrink-0 items-center gap-0.5">
                <Button
                  size="icon"
                  variant="ghost"
                  aria-label={`Rename ${person.display_name}`}
                  onClick={(e) => {
                    e.stopPropagation()
                    setEditing(person)
                  }}
                >
                  <Pencil className="h-4 w-4 text-zinc-400" />
                </Button>
                <Button
                  size="icon"
                  variant="ghost"
                  aria-label={`Delete ${person.display_name}`}
                  onClick={(e) => {
                    e.stopPropagation()
                    setPendingDelete(person)
                  }}
                  className="hover:bg-red-500/15 hover:text-red-400"
                >
                  <Trash2 className="h-4 w-4 text-zinc-400 hover:text-red-400" />
                </Button>
              </div>
            </div>
          ))}
        </div>
      )}

      <PeopleRenameDialog person={editing} onClose={() => setEditing(null)} />

      <AlertDialog.Root
        open={Boolean(pendingDelete)}
        onOpenChange={(open) => {
          if (!open && !deleteMutation.isPending) setPendingDelete(null)
        }}
      >
        <AlertDialog.Portal>
          <AlertDialog.Overlay className="fixed inset-0 z-[60] bg-black/70" />
          <AlertDialog.Content className="fixed left-1/2 top-1/2 z-[60] w-full max-w-md -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-zinc-800 bg-zinc-950 p-6 shadow-2xl">
            <AlertDialog.Title className="text-base font-semibold text-white">
              Delete &ldquo;{pendingDelete?.display_name}&rdquo;?
            </AlertDialog.Title>
            <AlertDialog.Description className="mt-2 text-sm text-zinc-400">
              This removes this person from all tagged photos and search results. The photos
              themselves will not be deleted.
            </AlertDialog.Description>
            <div className="mt-5 flex justify-end gap-2">
              <AlertDialog.Cancel asChild>
                <Button variant="ghost" disabled={deleteMutation.isPending}>
                  Cancel
                </Button>
              </AlertDialog.Cancel>
              <AlertDialog.Action asChild>
                <Button
                  variant="destructive"
                  disabled={deleteMutation.isPending}
                  onClick={(e) => {
                    e.preventDefault()
                    if (pendingDelete) deleteMutation.mutate(pendingDelete)
                  }}
                >
                  {deleteMutation.isPending ? 'Deleting…' : 'Delete Person'}
                </Button>
              </AlertDialog.Action>
            </div>
          </AlertDialog.Content>
        </AlertDialog.Portal>
      </AlertDialog.Root>
    </div>
  )
}
