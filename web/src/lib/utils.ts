import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

/** Merge Tailwind classes; the helper shadcn-vue components expect at @/lib/utils. */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}
