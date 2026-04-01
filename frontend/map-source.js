window.QslMapSource = (() => {
  function describe(settings) {
    const geographic = settings.map_type === 'tianditu_c';
    const tdt = geographic || settings.map_type === 'tianditu_w';
    if (!tdt) return {url: settings.tile_url, geographic: false, zoomOffset: 0, maxZoom: 18, labels: null};
    const url = new URL(settings.tile_url);
    const layer = url.pathname.match(/\/(img|vec|ter)_[cw]\/wmts/i)[1].toLowerCase();
    url.pathname = url.pathname.toLowerCase();
    const matrix = geographic ? 'c' : 'w';
    const parameters = {SERVICE: 'WMTS', REQUEST: 'GetTile', VERSION: '1.0.0', LAYER: layer, STYLE: 'default', TILEMATRIXSET: matrix, FORMAT: 'tiles', TILEMATRIX: '{z}', TILEROW: '{y}', TILECOL: '{x}'};
    for (const key of [...url.searchParams.keys()]) if (Object.hasOwn(parameters, key.toUpperCase())) url.searchParams.delete(key);
    for (const [key, value] of Object.entries(parameters)) url.searchParams.set(key, value);
    const template = value => value.toString().replace(/%7B/gi, '{').replace(/%7D/gi, '}');
    const result = {url: template(url), geographic, zoomOffset: geographic ? 1 : 0, maxZoom: geographic ? 17 : 18, labels: null};
    if (Number(settings.show_labels) === 1) {
      const label = {img: 'cia', vec: 'cva', ter: 'cta'}[layer];
      url.pathname = `/${label}_${matrix}/wmts`; url.searchParams.set('LAYER', label);
      result.labels = template(url);
    }
    return result;
  }
  return {describe};
})();
