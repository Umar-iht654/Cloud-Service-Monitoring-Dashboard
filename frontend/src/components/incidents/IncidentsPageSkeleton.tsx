function SkeletonBlock({ className }: { className: string }) {
  return <div className={`skeleton-block rounded-xl ${className}`} aria-hidden="true" />;
}

export function IncidentsPageSkeleton() {
  return (
    <div role="status" aria-label="Loading incidents" className="space-y-5">
      <span className="sr-only">Loading incidents</span>
      <div className="dashboard-hero rounded-[1.75rem] p-6 sm:p-8">
        <SkeletonBlock className="h-4 w-32 bg-slate-700" />
        <SkeletonBlock className="mt-5 h-10 w-56 max-w-full bg-slate-700" />
        <SkeletonBlock className="mt-4 h-5 w-[34rem] max-w-full bg-slate-700" />
      </div>
      <div className="grid gap-4 sm:grid-cols-3" aria-hidden="true">
        {[0, 1, 2].map((item) => (
          <div key={item} className="premium-surface rounded-2xl border border-slate-200/80 bg-white p-5">
            <SkeletonBlock className="h-4 w-24" />
            <SkeletonBlock className="mt-3 h-8 w-16" />
          </div>
        ))}
      </div>
      {[2, 4].map((rows) => (
        <div key={rows} className="premium-panel rounded-3xl p-5 sm:p-6" aria-hidden="true">
          <SkeletonBlock className="h-6 w-44" />
          <SkeletonBlock className="mt-2 h-4 w-72 max-w-full" />
          <div className="mt-6 space-y-3">
            {Array.from({ length: rows }, (_, item) => (
              <SkeletonBlock key={item} className="h-16 w-full" />
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}
