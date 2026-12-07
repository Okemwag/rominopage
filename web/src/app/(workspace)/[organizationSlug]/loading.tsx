export default function Loading() {
    return (
        <div role="status" aria-live="polite" className="flex min-h-[50vh] items-center justify-center">
            <div className="size-8 animate-spin rounded-full border-2 border-border border-t-brand" />
            <span className="sr-only">Loading</span>
        </div>
    );
}
