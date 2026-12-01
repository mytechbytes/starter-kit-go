// Create and edit forms. A form is its Zod rules and its fields; the same fields work in a page or in a dialog.
import { zodResolver } from '@hookform/resolvers/zod'
import { EyeIcon, EyeOffIcon } from 'lucide-react'
import { type ComponentProps, type ReactNode, createContext, useContext, useEffect, useId, useState } from 'react'
import { type FieldValues, FormProvider, type Resolver, useController, useForm, useFormContext } from 'react-hook-form'
import type { z } from 'zod'

import { PageHeader, Problem } from '@/components/app/page'
import { type Option, SelectOne } from '@/components/app/select-one'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardFooter } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'
import { DataError } from '@/data/source'
import { messageOf } from '@/lib/format'
import { cn } from '@/lib/utils'
import { msg, tr } from '@/lib/i18n'

type Rules = z.ZodType<FieldValues, FieldValues>

/** Set around fields that may be looked at but not changed. */
const ReadOnly = createContext(false)

interface FormOptions<S extends Rules> {
  schema: S
  defaultValues: z.input<S>
  onSubmit: (values: z.output<S>) => Promise<unknown>
  children: ReactNode
}

/** Whether the values hold an input of this name, such as "email" or "customFields.size". */
const has = (values: unknown, name: string) =>
  name.split('.').reduce<unknown>((at, part) => (at && typeof at === 'object' ? (at as Record<string, unknown>)[part] : undefined), values) !== undefined

function useSchemaForm<S extends Rules>({ schema, defaultValues, onSubmit }: Omit<FormOptions<S>, 'children'>) {
  const form = useForm<z.input<S>, unknown, z.output<S>>({
    // The resolver cannot carry the generic schema's types through; the form's own types do.
    resolver: zodResolver(schema) as unknown as Resolver<z.input<S>, unknown, z.output<S>>,
    defaultValues: defaultValues as never,
  })
  const submit = form.handleSubmit(async (values) => {
    try {
      await onSubmit(values)
    } catch (error) {
      // The server's rules are shown at the inputs they are about, if the form has them; otherwise above the form.
      const mine = error instanceof DataError ? Object.entries(error.fields).filter(([name]) => has(values, name)) : []
      if (mine.length === 0) form.setError('root', { message: messageOf(error) })
      for (const [index, [name, message]] of mine.entries()) form.setError(name as never, { message }, { shouldFocus: index === 0 })
    }
  })
  return { form, submit, busy: form.formState.isSubmitting, problem: form.formState.errors.root?.message }
}

/** A form by itself, with one button across it. */
export function Form<S extends Rules>({ submitLabel, children, ...options }: FormOptions<S> & { submitLabel: string }) {
  const { form, submit, busy, problem } = useSchemaForm(options)
  return (
    <FormProvider {...form}>
      <form onSubmit={submit} noValidate className="grid gap-4">
        {problem && <Problem>{problem}</Problem>}
        <FieldGroup>{children}</FieldGroup>
        <Button type="submit" disabled={busy}>
          {busy && <Spinner />}
          {tr(submitLabel)}
        </Button>
      </form>
    </FormProvider>
  )
}

/**
 * A form in columns, for a part of a page. `children` sit in a grid of six on wide screens: give each a column span.
 * Saving is offered once something has changed.
 */
export function ColumnsForm<S extends Rules>({ submitLabel = msg('Save changes'), children, ...options }: FormOptions<S> & { submitLabel?: string }) {
  const { form, submit, busy, problem } = useSchemaForm({
    ...options,
    onSubmit: async (values) => {
      await options.onSubmit(values)
      form.reset(values as never) // what is on screen is now what is saved
    },
  })
  const changed = form.formState.isDirty
  return (
    <FormProvider {...form}>
      <form onSubmit={submit} noValidate className="grid gap-5">
        {problem && <Problem>{problem}</Problem>}
        <div className="grid grid-cols-1 items-start gap-x-5 gap-y-5 sm:grid-cols-6">{children}</div>
        <div className="flex flex-wrap justify-end gap-2 border-t pt-5">
          <Button type="button" variant="outline" disabled={!changed || busy} onClick={() => form.reset()}>{tr('Discard changes')}</Button>
          <Button type="submit" disabled={!changed || busy}>
            {busy && <Spinner />}
            {tr(submitLabel)}
          </Button>
        </div>
      </form>
    </FormProvider>
  )
}

export function FormDialog<S extends Rules>({ open, onOpenChange, title, description, submitLabel = msg('Save'), destructive, ...options }: FormOptions<S> & {
  /** The button is red, for what cannot easily be undone. */
  destructive?: boolean
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description?: string
  submitLabel?: string
}) {
  const { form, submit, busy, problem } = useSchemaForm({
    ...options,
    onSubmit: async (values) => {
      await options.onSubmit(values)
      onOpenChange(false)
    },
  })
  // Each opening starts again from the given values.
  useEffect(() => {
    if (open) form.reset(options.defaultValues as never)
  }, [open]) // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <Dialog open={open} onOpenChange={(next) => !busy && onOpenChange(next)}>
      {/* A long form scrolls within the screen, so that its buttons can always be reached. */}
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-md">
        <FormProvider {...form}>
          <form onSubmit={submit} noValidate className="grid gap-4">
            <DialogHeader>
              <DialogTitle>{title}</DialogTitle>
              {description && <DialogDescription>{description}</DialogDescription>}
            </DialogHeader>
            {problem && <Problem>{problem}</Problem>}
            <FieldGroup>{options.children}</FieldGroup>
            <DialogFooter>
              <DialogClose render={<Button variant="outline" disabled={busy} />}>{tr('Cancel')}</DialogClose>
              <Button type="submit" variant={destructive ? 'destructive' : 'default'} disabled={busy}>
                {busy && <Spinner />}
                {tr(submitLabel)}
              </Button>
            </DialogFooter>
          </form>
        </FormProvider>
      </DialogContent>
    </Dialog>
  )
}

export function FormPage<S extends Rules>({ title, description, back, submitLabel = msg('Save'), children, aside, readOnly = false, ...options }: FormOptions<S> & {
  readOnly?: boolean
  title: ReactNode
  description?: ReactNode
  back: { to: string; label: string }
  submitLabel?: string
  /** Shown beside the form, such as details that cannot be edited. */
  aside?: ReactNode
}) {
  const { form, submit, busy, problem } = useSchemaForm({
    ...options,
    onSubmit: async (values) => {
      await options.onSubmit(values)
      form.reset(values as never) // what is on screen is now what is saved
    },
  })
  const changed = form.formState.isDirty

  return (
    <>
      <PageHeader title={title} description={description} back={back} />
      <div className={cn('grid items-start gap-4', aside ? 'lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]' : 'max-w-3xl')}>
        <FormProvider {...form}>
          <form onSubmit={submit} noValidate>
            <Card>
              <CardContent className="grid gap-4">
                {problem && <Problem>{problem}</Problem>}
                <ReadOnly value={readOnly}>
                  <FieldGroup>{children}</FieldGroup>
                </ReadOnly>
              </CardContent>
              <CardFooter className={cn('justify-end gap-2', readOnly && 'hidden')}>
                <Button type="button" variant="outline" disabled={!changed || busy} onClick={() => form.reset()}>{tr('Discard changes')}</Button>
                <Button type="submit" disabled={!changed || busy}>
                  {busy && <Spinner />}
                  {tr(submitLabel)}
                </Button>
              </CardFooter>
            </Card>
          </form>
        </FormProvider>
        {aside}
      </div>
    </>
  )
}

interface FieldProps {
  name: string
  label: string
  description?: ReactNode
}

/**
 * What an input points to as saying more about it: its description and what is wrong with it, so that both are read out
 * with the input (WCAG 1.3.1, 3.3.1).
 */
const about = (id: string, description: unknown, error: unknown) =>
  [description ? `${id}-hint` : '', error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined

export function TextField({ name, label, description, ...input }: FieldProps & Omit<ComponentProps<typeof Input>, 'name'>) {
  const id = useId()
  const { register, getFieldState, formState } = useFormContext()
  const { error } = getFieldState(name, formState)
  const readOnly = useContext(ReadOnly)
  return (
    <Field data-invalid={error !== undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Input id={id} aria-invalid={error !== undefined} aria-describedby={about(id, description, error)} readOnly={readOnly} {...input} {...register(name)} />
      {description && <FieldDescription id={`${id}-hint`}>{description}</FieldDescription>}
      <FieldError id={`${id}-error`} errors={[error]} />
    </Field>
  )
}

export function TextAreaField({ name, label, description, ...input }: FieldProps & Omit<ComponentProps<typeof Textarea>, 'name'>) {
  const id = useId()
  const { register, getFieldState, formState } = useFormContext()
  const { error } = getFieldState(name, formState)
  const readOnly = useContext(ReadOnly)
  return (
    <Field data-invalid={error !== undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Textarea id={id} aria-invalid={error !== undefined} aria-describedby={about(id, description, error)} readOnly={readOnly} {...input} {...register(name)} />
      {description && <FieldDescription id={`${id}-hint`}>{description}</FieldDescription>}
      <FieldError id={`${id}-error`} errors={[error]} />
    </Field>
  )
}

export function SelectField({ name, label, description, options, disabled }: FieldProps & { options: Option[]; disabled?: boolean }) {
  const id = useId()
  const { field, fieldState } = useController({ name })
  const readOnly = useContext(ReadOnly)
  return (
    <Field data-invalid={fieldState.error !== undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <SelectOne
        id={id}
        label={label}
        value={field.value as string}
        options={options}
        onChange={field.onChange}
        disabled={disabled || readOnly}
        ref={field.ref}
        onBlur={field.onBlur}
        aria-invalid={fieldState.error !== undefined}
        aria-describedby={about(id, description, fieldState.error)}
      />
      {description && <FieldDescription id={`${id}-hint`}>{description}</FieldDescription>}
      <FieldError id={`${id}-error`} errors={[fieldState.error]} />
    </Field>
  )
}

export function PasswordField(props: Omit<ComponentProps<typeof TextField>, 'type'>) {
  const [shown, setShown] = useState(false)
  return (
    <div className="relative">
      <TextField {...props} type={shown ? 'text' : 'password'} className="pr-10" />
      {/* Beside the input, which sits below the label (and above any message). */}
      <Button type="button" variant="ghost" size="icon-sm" className="absolute top-[1.9rem] right-0.5" aria-label={tr(shown ? msg('Hide {field}') : msg('Show {field}'), { field: tr(props.label).toLowerCase() })} onClick={() => setShown(!shown)}>
        {shown ? <EyeOffIcon /> : <EyeIcon />}
      </Button>
    </div>
  )
}

/** Several of a few: boxes under one question. The value is the list of those ticked. */
export function ChecksField({ name, label, options, description }: FieldProps & {
  options: { value: string; label: string; note?: string; /** Always ticked: it comes with the rest. */ fixed?: boolean }[]
}) {
  const id = useId()
  const { field, fieldState } = useController({ name })
  const chosen = (field.value ?? []) as string[]
  return (
    <Field data-invalid={fieldState.error !== undefined}>
      <fieldset className="grid gap-2" aria-invalid={fieldState.error !== undefined}>
        <legend className="mb-2 text-sm font-medium">{label}</legend>
        <div className="grid max-h-60 gap-2.5 overflow-y-auto rounded-lg border p-3">
          {options.map((option, i) => (
            <div key={option.value} className="flex items-start gap-2">
              <Checkbox
                id={`${id}-${i}`}
                className="mt-0.5"
                inputRef={i === 0 ? field.ref : undefined}
                checked={option.fixed || chosen.includes(option.value)}
                disabled={option.fixed}
                onCheckedChange={(checked) =>
                  // In the order offered, whatever order they were ticked in.
                  field.onChange(options.map((o) => o.value).filter((v) => (v === option.value ? checked === true : chosen.includes(v))))
                }
                onBlur={field.onBlur}
              />
              <FieldLabel htmlFor={`${id}-${i}`} className="block font-normal">
                {option.label}
                {option.note && <span className="block font-mono text-xs break-all text-muted-foreground">{option.note}</span>}
              </FieldLabel>
            </div>
          ))}
        </div>
      </fieldset>
      {description && <FieldDescription>{description}</FieldDescription>}
      <FieldError errors={[fieldState.error]} />
    </Field>
  )
}

/** A single box to tick, with its words beside it. */
export function CheckboxField({ name, label, children }: { name: string; label?: string; children?: ReactNode }) {
  const id = useId()
  const { field, fieldState } = useController({ name })
  return (
    <Field data-invalid={fieldState.error !== undefined}>
      <div className="flex items-start gap-2">
        <Checkbox
          id={id}
          className="mt-0.5"
          inputRef={field.ref}
          checked={field.value === true}
          onCheckedChange={(checked) => field.onChange(checked === true)}
          onBlur={field.onBlur}
          aria-invalid={fieldState.error !== undefined}
        />
        <FieldLabel htmlFor={id} className="block font-normal">{children ?? label}</FieldLabel>
      </div>
      <FieldError errors={[fieldState.error]} />
    </Field>
  )
}
