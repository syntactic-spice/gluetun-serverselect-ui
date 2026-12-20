import { useEffect, useRef, type ReactNode } from "react";
import { X } from "lucide-react";
import { Button } from "./components/ui/button";

export function Modal({
  title,
  children,
  close,
}: {
  title: string;
  children: ReactNode;
  close: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    ref.current?.showModal();
  }, []);
  return (
    <dialog
      ref={ref}
      onCancel={close}
      aria-label={title}
      onClick={(e) => {
        if (e.target === e.currentTarget) close();
      }}
    >
      <div className="p-5">
        <div className="flex justify-between items-center mb-4">
          <h2>{title}</h2>
          <Button
            size="icon"
            variant="ghost"
            onClick={close}
            aria-label="Close"
          >
            <X />
          </Button>
        </div>
        {children}
      </div>
    </dialog>
  );
}
