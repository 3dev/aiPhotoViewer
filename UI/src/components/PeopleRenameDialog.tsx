import React, { useEffect, useState } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ApiError } from '@/api/client'
import { peopleApi } from '@/api/people'
import type { Person } from '@/types/api'
import { Button } from './ui/button'
import { Input } from './ui/input'

interface PeopleRenameDialogProps {
  person: Person | null
  onClose: () => void
}

export function PeopleRenameDialog({ person, onClose }: PeopleRenameDialogProps) {
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [conflictPerson, setConflictPerson] = useState<Person | null>(null)

  useEffect(() => {
    setName(person?.display_name ?? '')
    setConflictPerson(null)
  }, [person])

  const renameMutation = useMutation({
    mutationFn: ({ displayName, merge }: { displayName: string; merge: boolean }) =>
      peopleApi.rename(person!.id, { display_name: displayName, merge }),
    onSuccess: (_, vars) => {
      queryClient.invalidateQueries({ queryKey: ['people'] })
      queryClient.invalidateQueries({ queryKey: ['photos'] })
      queryClient.invalidateQueries({ queryKey: ['search'] })
      toast.success(vars.merge ? 'People merged successfully' : 'Person renamed')
      onClose()
    },
    onError: (err: Error) => {
      if (err instanceof ApiError && err.code === 'PERSON_EXISTS' && err.existingPerson) {
        setConflictPerson(err.existingPerson)
      } else {
        toast.error(err.message)
      }
    },
  })

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return
    renameMutation.mutate({ displayName: name.trim(), merge: false })
  }

  return (
    <Dialog.Root open={Boolean(person)} onOpenChange={(o) => !o && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-md -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-zinc-800 bg-zinc-950 p-6 shadow-2xl">
          <Dialog.Title className="text-lg font-semibold text-white">
            Rename Person
          </Dialog.Title>
          <Dialog.Description className="mt-1 text-xs text-zinc-400">
            Updates every photo tagged with &ldquo;{person?.display_name}&rdquo;.
          </Dialog.Description>

          {!conflictPerson ? (
            <form onSubmit={handleSubmit} className="mt-4 space-y-4">
              <Input
                value={name}
                onChange={(e) => setName(e.target.value)}
                autoFocus
                placeholder="New display name"
              />
              <div className="flex justify-end gap-2">
                <Button variant="ghost" onClick={onClose}>
                  Cancel
                </Button>
                <Button type="submit" disabled={!name.trim() || renameMutation.isPending}>
                  {renameMutation.isPending ? 'Saving…' : 'Save Name'}
                </Button>
              </div>
            </form>
          ) : (
            <div className="mt-4 space-y-4 rounded-xl border border-amber-500/40 bg-amber-500/10 p-4">
              <p className="text-sm text-amber-200">
                A person named <strong>{conflictPerson.display_name}</strong> already exists (
                {conflictPerson.photo_count} photo{conflictPerson.photo_count === 1 ? '' : 's'}).
                Merge all photos from <strong>{person?.display_name}</strong> into{' '}
                <strong>{conflictPerson.display_name}</strong>?
              </p>
              <div className="flex justify-end gap-2">
                <Button variant="ghost" onClick={() => setConflictPerson(null)}>
                  Back
                </Button>
                <Button
                  disabled={renameMutation.isPending}
                  onClick={() =>
                    renameMutation.mutate({
                      displayName: conflictPerson.display_name,
                      merge: true,
                    })
                  }
                >
                  Confirm Merge
                </Button>
              </div>
            </div>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
