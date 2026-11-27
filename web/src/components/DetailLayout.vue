<!-- Detail page frame: body on the left, attributes on the right, discussion below. -->
<template>
  <article class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_16rem]">
    <div class="min-w-0" data-testid="detail-body">
      <slot />
    </div>
    <aside class="min-w-0" data-testid="detail-aside">
      <slot name="aside" />
    </aside>
    <div class="lg:col-span-2" data-testid="detail-below">
      <slot name="below" />
    </div>
  </article>
</template>
