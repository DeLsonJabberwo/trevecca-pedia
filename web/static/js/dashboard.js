function dashboardEventSource(event) {
    const source = event.currentTarget?.dataset.eventSource
    if (source) return source

    const suffix = '-event-items'
    const targetID = event.detail.target?.id
    if (!targetID?.endsWith(suffix)) return ''
    return targetID.slice(0, -suffix.length)
}

function dashboardBeforePrepend(event) {
    const source = dashboardEventSource(event)
    if (!source) return
    if (event.detail.target?.id !== `${source}-event-items`) return

    const template = document.createElement('template')
    template.innerHTML = event.detail.xhr.responseText
    const row = template.content.querySelector('article[id]')
    if (!row) {
        event.detail.shouldSwap = false
        return
    }

    const container = document.getElementById(`${source}-events`)
    container.querySelector('[aria-label="Loading events"]')?.remove()
    container.dataset.swapEventID = row.id
    const existing = document.getElementById(row.id)
    if (existing) {
        container.dataset.prependUpdate = 'true'
        event.detail.target = existing
        event.detail.swapOverride = 'outerHTML'
        return
    }

    container.dataset.prependScrollTop = container.scrollTop
    container.dataset.prependScrollHeight = container.scrollHeight
}

function dashboardAfterPrepend(event) {
    const source = dashboardEventSource(event)
    if (!source) return

    const container = document.getElementById(`${source}-events`)
    if (!container.dataset.swapEventID) return
    const oldScrollTop = Number(container.dataset.prependScrollTop)
    const oldScrollHeight = Number(container.dataset.prependScrollHeight)
    const isUpdate = container.dataset.prependUpdate === 'true'
    document.getElementById(`${source}-events-empty`)?.remove()

    if (!isUpdate && oldScrollTop > 0) {
        container.scrollTop = oldScrollTop + container.scrollHeight - oldScrollHeight
    }

    const row = document.getElementById(container.dataset.swapEventID)
    if (row && !window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
        row.animate([
            { transform: 'scale(0.8)', transformOrigin: 'top center' },
            { transform: 'scale(1)', transformOrigin: 'top center' },
        ], {
            duration: 350,
            easing: 'cubic-bezier(0.16, 1, 0.3, 1)',
        })
    }

    delete container.dataset.prependScrollTop
    delete container.dataset.prependScrollHeight
    delete container.dataset.prependUpdate
    delete container.dataset.swapEventID
}
