const form = document.querySelector('form'), pin = document.querySelector('#pin'), problem = document.querySelector('p')
const button = document.querySelector('button')
const wrong = {
  403: 'That isn’t the PIN.',
  429: 'Too many wrong guesses. Wait a minute, then try again.',
}

const knock = () => fetch('door/pin', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ pin: pin.value }) }).then(r => r.status, () => 0)

form.addEventListener('submit', async e => {
  e.preventDefault()
  button.disabled = true
  problem.textContent = ''
  const status = await knock()
  if (status === 204) return location.reload()
  button.disabled = false
  problem.textContent = wrong[status] || 'The game isn’t answering.'
  pin.select()
})
