const { randomBytes, createHash } = require('node:crypto');

// Keep the enum available for modules that construct their client at import time.
const RedirectMethod = { Web: 'web', App: 'app', AppURI: 'appURI', ClientIdMetadataDocument: 'clientIdMetadataDocument', Loopback: 'loopback' };

function createOAuth(config, hostCall) {
  // Suspend the original view until Wox restarts it with the saved token.
  // Never give a non-loopback client a fabricated redirect or authorization code.
  function manualLogin(client) {
    if (config.launchType === 'background' || config.command.mode !== 'view') throw new Error('Manual OAuth login requires a foreground view');
    return hostCall('oauthConnect', { provider: client.provider, name: client.options.providerName });
  }

  class PKCEClient {
    constructor(options) {
      if (!options?.providerName) throw new Error('OAuth client without a provider name is not supported');
      this.options = { ...options };
      this.provider = options.providerId || options.providerName;
    }

    async getTokens() {
      const tokens = await hostCall('oauthGet', { provider: this.provider });
      if (!tokens) return undefined;
      return { ...tokens, isExpired: () => tokens.expiresIn != null && Date.now() >= tokens.createdAt + tokens.expiresIn * 1000 };
    }

    async setTokens(value) {
      const token = {
        accessToken: value.accessToken ?? value.access_token,
        refreshToken: value.refreshToken ?? value.refresh_token,
        idToken: value.idToken ?? value.id_token,
        expiresIn: value.expiresIn ?? value.expires_in,
        scope: value.scope, tokenType: value.tokenType ?? value.token_type, createdAt: Date.now()
      };
      if (!token.accessToken || typeof token.accessToken !== 'string') throw new Error('Missing OAuth access token');
      if (token.expiresIn !== undefined && !Number.isFinite(token.expiresIn)) throw new Error('Invalid OAuth expiration');
      await hostCall('oauthSet', { provider: this.provider, token });
    }

    async removeTokens() {
      await hostCall('oauthRemove', { provider: this.provider });
    }

    async authorizationRequest(options) {
      if (config.launchType === 'background') throw new Error('OAuth requires a foreground command');
      if (this.options.redirectMethod !== RedirectMethod.Loopback) return manualLogin(this);
      const url = new URL(options.endpoint);
      if (url.protocol !== 'https:' || url.username || url.password || url.hash || !options.clientId ||
          /(^|\.)raycast\.com\.?$/i.test(url.hostname)) throw new Error('Invalid OAuth endpoint or client');
      const codeVerifier = randomBytes(32).toString('base64url');
      const codeChallenge = createHash('sha256').update(codeVerifier).digest('base64url');
      const state = randomBytes(32).toString('base64url');
      const redirectURI = await hostCall('oauthPrepare', { state, provider: this.provider });
      const query = { ...options.extraParameters, client_id: options.clientId, redirect_uri: redirectURI,
        response_type: 'code', scope: options.scope || '', code_challenge: codeChallenge, code_challenge_method: 'S256', state };
      for (const [key, value] of Object.entries(query)) url.searchParams.set(key, value);
      this.request = Object.freeze({ ...options, codeVerifier, codeChallenge, state, redirectURI,
        authorizationURL: url.href, toURL() { return this.authorizationURL; } });
      return this.request;
    }

    async authorize(options) {
      if (config.launchType === 'background') throw new Error('OAuth requires a foreground command');
      if (this.options.redirectMethod !== RedirectMethod.Loopback) return manualLogin(this);
      const request = options.url ? this.request : options.authorizationURL ? options : await this.authorizationRequest(options);
      if (!request || request !== this.request || (options.url && options.url !== request.authorizationURL)) {
        throw new Error('OAuth authorization requires the original loopback request');
      }
      this.request = undefined;
      return hostCall('oauthAuthorize', { provider: this.provider, state: request.state, url: request.authorizationURL });
    }
  }
  return { PKCEClient, RedirectMethod };
}
module.exports = { createOAuth };
