import { cn } from "@/lib/utils"
import { Loader2Icon } from "lucide-react"
import { tr } from "@/lib/i18n"

function Spinner({ className, ...props }: React.ComponentProps<"svg">) {
  return (
    <Loader2Icon data-slot="spinner" role="status" aria-label={tr("Loading")} className={cn("size-4 animate-spin", className)} {...props} />
  )
}

export { Spinner }
