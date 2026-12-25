/* Strict peer authentication — what to ask before it is switched.
 *
 * On: this end refuses a peer that does not prove itself on the handshake, so
 * the token never crosses the wire. An older end cannot prove itself, so turning
 * it on before the other end is updated locks that end out; turning it off
 * lets a plain peer in again. Said before, not after. */

export function peerAuthPrompt(name, on) {
  return on
    ? {
        title: `Turn off strict peer authentication on <q>${name}</q>?`,
        body: 'The token may be sent in the clear. The tunnel restarts.',
        go: 'Turn off',
      }
    : {
        title: `Turn on strict peer authentication on <q>${name}</q>?`,
        body: 'The other end must be v2.0.0 or later, or it is locked out. The tunnel restarts.',
        go: 'Turn on',
      };
}
