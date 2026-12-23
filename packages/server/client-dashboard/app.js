/* Arus client dashboard - dependency-free vanilla JS. */
const API = '/api/v1'
const $ = (id) => document.getElementById(id)

const request = async (path, options = {}) => {
    const response = await fetch(`${API}${path}`, {
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', 'x-request-from': 'internal' },
        ...options
    })
    if (!response.ok) {
        let message = `HTTP ${response.status}`
        try {
            const body = await response.json()
            message = body.message || body.error || message
        } catch {
            /* keep the default message */
        }
        throw new Error(message)
    }
    return response.json()
}

const setStatus = (text, isError = false) => {
    const element = $('global-status')
    element.textContent = text
    element.classList.toggle('error', isError)
}

const h = (tag, attrs = {}, ...children) => {
    const element = document.createElement(tag)
    for (const [key, value] of Object.entries(attrs)) {
        if (key.startsWith('on')) element.addEventListener(key.slice(2), value)
        else element.setAttribute(key, value)
    }
    for (const child of children) {
        element.append(child instanceof Node ? child : document.createTextNode(String(child)))
    }
    return element
}

const renderTable = (container, headers, rows) => {
    container.replaceChildren()
    if (!rows.length) {
        container.append(h('p', { class: 'muted' }, 'Tidak ada data.'))
        return
    }
    const head = h('tr', {}, ...headers.map((header) => h('th', {}, header)))
    const body = rows.map((cells) => h('tr', {}, ...cells.map((cell) => h('td', {}, cell))))
    container.append(h('table', {}, h('thead', {}, head), h('tbody', {}, ...body)))
}

const showApp = () => {
    $('login-view').classList.add('hidden')
    $('app-view').classList.remove('hidden')
    $('logout').classList.remove('hidden')
}

const showLogin = () => {
    $('login-view').classList.remove('hidden')
    $('app-view').classList.add('hidden')
    $('logout').classList.add('hidden')
}

const loadQuota = async () => {
    const chatflowId = $('quota-chatflow').value.trim()
    if (!chatflowId) return setStatus('Isi Chatflow ID untuk cek kuota.', true)
    const result = $('quota-result')
    result.replaceChildren(h('p', { class: 'muted' }, 'Memuat...'))
    try {
        const quota = await request(`/whatsapp/quota?chatflowId=${encodeURIComponent(chatflowId)}`)
        const percent = quota.quota > 0 ? Math.min(100, Math.round((quota.used / quota.quota) * 100)) : 0
        const bar = h('div', { class: 'progress' + (quota.exceeded ? ' exceeded' : '') }, h('div', { style: `width:${percent}%` }))
        result.replaceChildren(
            h('p', {}, `${quota.used} terpakai dari ${quota.quota || 'tak terbatas'} (${quota.monthKey})`),
            bar,
            quota.exceeded ? h('p', { class: 'status error' }, 'Kuota bulan ini sudah habis - balasan bot berhenti sampai top-up.') : h('p', { class: 'muted' }, 'Kuota tersedia.')
        )
    } catch (error) {
        result.replaceChildren()
        setStatus(`Gagal memuat kuota: ${error.message}`, true)
    }
}

const loadTenants = async () => {
    try {
        const tenants = await request('/whatsapp/tenants')
        renderTable(
            $('tenants-table'),
            ['Nama', 'Nomor WA (phone id)', 'Chatflow', 'Kuota/bln', 'Status'],
            tenants.map((tenant) => [tenant.name, tenant.phoneNumberId, tenant.chatflowId, tenant.monthlyQuota, tenant.enabled ? 'aktif' : 'nonaktif'])
        )
    } catch (error) {
        setStatus(`Gagal memuat tenant: ${error.message}`, true)
    }
}

const toggleHandover = async (button, chatflowId, contact) => {
    button.disabled = true
    try {
        const state = await request(`/whatsapp/contacts/${encodeURIComponent(contact)}/state?chatflowId=${encodeURIComponent(chatflowId)}`)
        const next = state.mode === 'human' ? 'bot' : 'human'
        await request(`/whatsapp/contacts/${encodeURIComponent(contact)}/state`, {
            method: 'PUT',
            body: JSON.stringify({ chatflowId, mode: next })
        })
        button.textContent = next === 'human' ? 'Kembalikan ke bot' : 'Ambil alih'
        setStatus(next === 'human' ? `Kontak ${contact} dialihkan ke admin manusia.` : `Kontak ${contact} kembali ke bot.`)
    } catch (error) {
        setStatus(`Gagal mengubah mode: ${error.message}`, true)
    } finally {
        button.disabled = false
    }
}

const loadMessages = async () => {
    const chatflowId = $('msg-chatflow').value.trim()
    if (!chatflowId) return setStatus('Isi Chatflow ID untuk memuat pesan.', true)
    const params = new URLSearchParams({ chatflowId })
    const contact = $('msg-contact').value.trim()
    const direction = $('msg-direction').value
    if (contact) params.set('contact', contact)
    if (direction) params.set('direction', direction)
    try {
        const messages = await request(`/whatsapp/messages?${params.toString()}`)
        renderTable(
            $('messages-table'),
            ['Waktu', 'Arah', 'Kontak', 'Teks', 'Aksi'],
            messages.map((message) => [
                new Date(message.createdDate).toLocaleString(),
                h('span', { class: `badge ${message.direction}` }, message.direction),
                message.contact,
                message.text.length > 80 ? `${message.text.slice(0, 80)}...` : message.text,
                h('button', { class: 'small ghost', onclick: (event) => toggleHandover(event.target, chatflowId, message.contact) }, 'Alihkan mode')
            ])
        )
    } catch (error) {
        setStatus(`Gagal memuat pesan: ${error.message}`, true)
    }
}

$('login-form').addEventListener('submit', async (event) => {
    event.preventDefault()
    $('login-status').textContent = ''
    try {
        await request('/auth/login', {
            method: 'POST',
            body: JSON.stringify({ email: $('email').value.trim(), password: $('password').value })
        })
        showApp()
        loadTenants()
    } catch (error) {
        $('login-status').textContent = `Gagal masuk: ${error.message}`
    }
})

$('logout').addEventListener('click', async () => {
    try {
        await request('/auth/logout', { method: 'POST' })
    } catch {
        /* ignore */
    }
    showLogin()
})

$('quota-check').addEventListener('click', loadQuota)
$('tenants-refresh').addEventListener('click', loadTenants)
$('msg-load').addEventListener('click', loadMessages)

request('/auth/me')
    .then(() => {
        showApp()
        loadTenants()
    })
    .catch(() => showLogin())
