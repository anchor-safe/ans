export type SlugKind = 'project' | 'env' | 'secret'

const CYRILLIC: Record<string, string> = {
  а: 'a', б: 'b', в: 'v', г: 'g', д: 'd', е: 'e', ё: 'e', ж: 'zh', з: 'z', и: 'i', й: 'y',
  к: 'k', л: 'l', м: 'm', н: 'n', о: 'o', п: 'p', р: 'r', с: 's', т: 't', у: 'u', ф: 'f',
  х: 'kh', ц: 'ts', ч: 'ch', ш: 'sh', щ: 'sch', ъ: '', ы: 'y', ь: '', э: 'e', ю: 'yu', я: 'ya',
  і: 'i', ї: 'yi', є: 'ye', ґ: 'g', ў: 'u',
}

export function slugKindPattern(kind: SlugKind): RegExp {
  return kind === 'secret' ? /^[a-z0-9][a-z0-9._-]{0,127}$/ : /^[a-z0-9][a-z0-9.-]{0,62}$/
}

export function slugMaxLength(kind: SlugKind): number {
  return kind === 'secret' ? 128 : 63
}

function fallbackFor(kind: SlugKind): string {
  return kind === 'project' ? 'project' : kind === 'env' ? 'env' : 'secret'
}

function slugBase(value: string, kind: SlugKind): string {
  const lower = value.normalize('NFC').trim().toLowerCase()
  let out = ''
  for (const char of lower) {
    if ((char >= 'a' && char <= 'z') || (char >= '0' && char <= '9')) {
      out += char
      continue
    }
    if (Object.prototype.hasOwnProperty.call(CYRILLIC, char)) {
      out += CYRILLIC[char]
      continue
    }
    const stripped = char.normalize('NFKD').replace(/[\u0300-\u036f]/g, '')
    if (/^[a-z0-9]+$/.test(stripped)) {
      out += stripped
    } else {
      out += '-'
    }
  }
  let slug = out.replace(/-+/g, '-').replace(/^-+|-+$/g, '')
  slug = slug.slice(0, slugMaxLength(kind)).replace(/-+$/g, '')
  return slug === '' ? fallbackFor(kind) : slug
}

/** Generate a valid slug from a free-form display name. */
export function slugify(value: string, kind: SlugKind): string {
  return slugBase(value, kind)
}

export function isValidSlug(slug: string, kind: SlugKind): boolean {
  return slugKindPattern(kind).test(slug)
}

export function suggestSlug(base: string, taken: Iterable<string>, kind: SlugKind): string {
  const takenSet = taken instanceof Set ? (taken as Set<string>) : new Set(taken)
  const max = slugMaxLength(kind)
  let seed = isValidSlug(base, kind) ? base : slugBase(base, kind)
  if (!takenSet.has(seed)) {
    return seed
  }
  for (let index = 2; index < 10000; index++) {
    const suffix = `-${index}`
    let prefix = seed
    if (prefix.length + suffix.length > max) {
      prefix = prefix.slice(0, Math.max(1, max - suffix.length)).replace(/[.-]+$/g, '')
      if (prefix === '') {
        prefix = fallbackFor(kind)
      }
    }
    const candidate = prefix + suffix
    if (!takenSet.has(candidate)) {
      return candidate
    }
  }
  return `${seed}-2`
}
