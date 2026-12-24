// Everything is built from text and attributes, never from markup, so nothing a
// model writes can become part of the page.
export const $ = s => document.querySelector(s)

// el makes an element. Options that aren't properties, such as data-id and
// aria-label, become attributes.
export function el(tag, options = {}, ...children) {
  const { css = {}, ...rest } = options
  const e = document.createElement(tag)
  for (const [k, v] of Object.entries(rest)) k in e ? (e[k] = v) : e.setAttribute(k, v)
  for (const [k, v] of Object.entries(css)) e.style.setProperty(k, v)
  e.append(...children.filter(c => c !== undefined && c !== ''))
  return e
}

export function draw(tag, attributes, ...children) {
  const e = document.createElementNS('http://www.w3.org/2000/svg', tag)
  for (const [k, v] of Object.entries(attributes)) e.setAttribute(k, v)
  e.append(...children)
  return e
}
