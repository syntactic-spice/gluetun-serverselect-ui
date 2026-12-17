import * as React from "react";
import { Slot } from "@radix-ui/react-slot";
import { cva, type VariantProps } from "class-variance-authority";
import { twMerge } from "tailwind-merge";
import { clsx } from "clsx";

const variants = cva(
  "inline-flex items-center justify-center gap-2 shrink-0 whitespace-nowrap rounded-lg text-sm font-bold transition-colors disabled:opacity-50 disabled:pointer-events-none [&_svg]:size-4",
  {
    variants: {
      variant: {
        default: "bg-accent text-ink hover:brightness-110",
        outline: "bg-panel shadow-(--shadow-small) hover:bg-hover",
        ghost: "hover:bg-hover",
        danger: "bg-danger text-ink hover:brightness-110",
      },
      size: { default: "h-10 px-4", icon: "size-10", sm: "h-8 px-3 text-xs" },
    },
    defaultVariants: { variant: "default", size: "default" },
  },
);
export function Button({
  className,
  variant,
  size,
  asChild = false,
  ...props
}: React.ComponentProps<"button"> &
  VariantProps<typeof variants> & { asChild?: boolean }) {
  const Comp = asChild ? Slot : "button";
  return (
    <Comp
      type="button"
      className={twMerge(clsx(variants({ variant, size }), className))}
      {...props}
    />
  );
}
