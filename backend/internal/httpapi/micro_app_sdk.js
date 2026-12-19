/* Sun-Panel Next micro app SDK.
 *
 * Load it from /api/v1/micro-apps/sdk.js inside your package:
 *   <script src="/api/v1/micro-apps/sdk.js"></script>
 * The host page answers the calls below only after the user installed the
 * package and the manifest declared the matching permission:
 *   storage.*  -> micro_app.storage
 *   notes.list -> notes.read
 *   dashboard.get -> dashboard.read
 *   network.fetch -> network (each target host must be allowlisted in the
 *                     manifest's network_domains; requests go through the
 *                     platform proxy because the sandbox forbids direct access)
 * settings.get needs no permission: a package always reads its own settings.
 */
(function () {
  'use strict';
  if (window.sunPanel) return;
  var pending = {};
  var sequence = 0;
  var context = null;
  var readyCallbacks = [];
  var ready = false;

  window.addEventListener('message', function (event) {
    var data = event.data;
    if (!data || data.source !== 'sun-panel-host') return;
    if (data.type === 'init') {
      context = data.app || null;
      ready = true;
      var callbacks = readyCallbacks.slice();
      readyCallbacks.length = 0;
      callbacks.forEach(function (callback) { callback(context); });
      return;
    }
    if (data.type === 'result') {
      var entry = pending[data.id];
      if (!entry) return;
      delete pending[data.id];
      if (data.ok) entry.resolve(data.result);
      else entry.reject(new Error(data.error || 'micro_app_api_failed'));
    }
  });

  function call(method, params, timeoutMs) {
    return new Promise(function (resolve, reject) {
      if (!window.parent || window.parent === window) {
        reject(new Error('micro_app_api_unavailable'));
        return;
      }
      var id = ++sequence;
      pending[id] = { resolve: resolve, reject: reject };
      window.parent.postMessage({ source: 'sun-panel-app', type: 'call', id: id, method: method, params: params || {} }, '*');
      setTimeout(function () {
        if (pending[id]) {
          delete pending[id];
          reject(new Error('micro_app_api_timeout'));
        }
      }, timeoutMs || 15000);
    });
  }

  window.sunPanel = {
    get app() { return context; },
    onReady: function (callback) {
      if (typeof callback !== 'function') return;
      if (ready) callback(context);
      else readyCallbacks.push(callback);
    },
    storage: {
      list: function () { return call('storage.list'); },
      get: function (key) {
        return call('storage.get', { key: key }).then(function (value) {
          return value === null ? undefined : value;
        });
      },
      set: function (key, value) { return call('storage.set', { key: key, value: value }); },
      remove: function (key) { return call('storage.remove', { key: key }); }
    },
    settings: {
      get: function () { return call('settings.get'); }
    },
    notes: {
      list: function () { return call('notes.list'); }
    },
    dashboard: {
      get: function () { return call('dashboard.get'); }
    },
    network: {
      /**
       * Fetch through the platform proxy. Options mirror a subset of fetch():
       * { method, headers, body }. Body is a string (usually JSON text).
       * Resolves to { status, headers, body } where body is a base64 string;
       * use sunPanel.network.json for the common JSON case.
       */
      fetch: function (url, options) {
        options = options || {};
        return call('network.fetch', {
          url: String(url || ''),
          method: options.method || 'GET',
          headers: options.headers || {},
          body: typeof options.body === 'string' ? options.body : (options.body === undefined || options.body === null ? '' : String(options.body))
        }, 30000);
      },
      /** Convenience wrapper: parse a JSON response body, null when empty. */
      json: function (url, options) {
        return this.fetch(url, options).then(function (response) {
          if (!response.body) return null;
          var text = '';
          try { text = atob(response.body); } catch (error) { throw new Error('micro_app_network_bad_response'); }
          try { return JSON.parse(text); } catch (error) { throw new Error('micro_app_network_bad_response'); }
        });
      }
    }
  };
})();
