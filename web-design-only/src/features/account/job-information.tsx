// The job information table of a profile. Those who may edit users may add and change it.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { EllipsisIcon, PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react'
import { useState } from 'react'

import { type JobRecord, profileApi } from '@/api'
import { type Action, useRunAction } from '@/components/app/actions'
import { Part } from '@/components/app/details'
import { FormDialog, TextField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useCan } from '@/auth/session'
import { profileKey } from '@/features/account/fields'
import { longDay, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'

const needed = (what: string) => z.string().trim().min(1, `Enter ${what}.`).max(80, 'Use at most 80 characters.')
const rules = z.object({
  department: needed('a department'),
  division: needed('a division'),
  manager: needed('a manager'),
  startDate: z.iso.date('Enter a date.'),
  location: needed('a location'),
})
const empty = { department: '', division: '', manager: '', startDate: '', location: '' }

export function JobInformation({ viewAll, limit }: { viewAll?: string; limit?: number }) {
  const can = useCan()
  const client = useQueryClient()
  const mayChange = can('users.update')
  const { data, error, refetch } = useQuery({ queryKey: [...profileKey, 'jobs'], queryFn: profileApi.jobs })
  const { run, busy } = useRunAction(profileKey[0])
  // null: closed; 'new', or the record being changed.
  const [editing, setEditing] = useState<JobRecord | 'new' | null>(null)
  const current = editing && editing !== 'new' ? editing : undefined

  const remove: Action<JobRecord> = {
    id: 'delete',
    label: 'Delete',
    destructive: true,
    confirm: ([j]) => ({ title: 'Delete this job information?', description: `${j.department}, from ${longDay(j.startDate)}. This cannot be undone.`, action: 'Delete' }),
    run: ([j]) => profileApi.removeJob(j.id),
    done: () => 'Deleted.',
  }

  return (
    <Part
      title="Job information"
      viewAll={limit !== undefined && data && data.length > limit ? viewAll : undefined}
      action={
        mayChange && (
          <Button variant="link" className="px-0 text-primary-strong" onClick={() => setEditing('new')}>
            <PlusIcon />
            Add info
          </Button>
        )
      }
    >
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="h-40" />
      ) : data.length === 0 ? (
        <p className="text-muted-foreground">No job information yet.</p>
      ) : (
        <div className="overflow-x-auto border-b">
          <Table>
            <TableHeader>
              <TableRow>
                {['Department', 'Division', 'Manager', 'Hire date', 'Location'].map((h) => (
                  <TableHead key={h} className="pl-0 text-xs font-medium tracking-wide text-muted-foreground uppercase">{h}</TableHead>
                ))}
                {mayChange && <TableHead className="w-10"><span className="sr-only">Actions</span></TableHead>}
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.slice(0, limit).map((j) => (
                <TableRow key={j.id}>
                  {[j.department, j.division, j.manager, longDay(j.startDate), j.location].map((cell, i) => (
                    <TableCell key={i} className="py-4 pl-0">{cell}</TableCell>
                  ))}
                  {mayChange && (
                    <TableCell className="text-right">
                      <DropdownMenu>
                        <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${j.department}, ${j.division}`} disabled={busy} />}>
                          <EllipsisIcon />
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" className="w-36">
                          <DropdownMenuItem onClick={() => setEditing(j)}><PencilIcon />Edit</DropdownMenuItem>
                          <DropdownMenuItem variant="destructive" onClick={() => void run(remove, [j])}><Trash2Icon />Delete</DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    </TableCell>
                  )}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
      <FormDialog
        open={editing !== null}
        onOpenChange={(open) => !open && setEditing(null)}
        title={current ? 'Edit job information' : 'Add job information'}
        submitLabel={current ? 'Save' : 'Add'}
        schema={rules}
        defaultValues={current ?? empty}
        onSubmit={async (input) => {
          if (current) await profileApi.saveJob(current.id, input)
          else await profileApi.addJob(input)
          toast.success('Saved.')
          await client.invalidateQueries({ queryKey: profileKey })
        }}
      >
        <TextField name="department" label="Department" />
        <TextField name="division" label="Division" />
        <TextField name="manager" label="Manager" />
        <TextField name="startDate" label="Hire date" type="date" />
        <TextField name="location" label="Location" />
      </FormDialog>
    </Part>
  )
}
