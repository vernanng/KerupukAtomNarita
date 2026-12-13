(() => {
  const context = document.modelContext;
  if (!context?.registerTool) return;

  let current, lifecycle;
  function sync() {
    const form = document.querySelector('form.warisan-order[data-ready]');
    if (form === current) return;
    lifecycle?.abort();
    current = form;
    if (!form) return;

    lifecycle = new AbortController();
    const { signal } = lifecycle;
    const fields = [...form.querySelectorAll('.choice input[type="number"]')];
    const products = fields.map(field => {
      const card = field.closest('.choice');
      return {
        field, stock: card.querySelector('[data-stock-label]').dataset,
        id: field.name, name: card.querySelector('strong').textContent.trim(),
        grams: Number(field.dataset.packGrams || 1000),
        priceIDR: Number(field.dataset.price || form.dataset.price),
      };
    });
    const available = stock => Number(stock.availableGrams ?? stock.available * 1000);
    const quantity = field => field.value === '' && !field.validity.badInput ? 0 : field.valueAsNumber;
    function list() {
      return products.map(({ field, stock, ...product }) => ({
        ...product, quantity: quantity(field),
        inStock: Number.isFinite(available(stock)) ? available(stock) >= product.grams : null,
      }));
    }

    async function register(name, description, properties, readOnlyHint, run) {
      try {
        await context.registerTool({
          name, description, annotations: { readOnlyHint },
          inputSchema: { type: 'object', properties, additionalProperties: false },
          execute(input) {
            if (signal.aborted || !form.isConnected || form.dataset.orderReceived) {
              return { error: 'Formulir pesanan tidak aktif.' };
            }
            if (!input || typeof input !== 'object' || Array.isArray(input) ||
                Object.keys(input).some(key => !Object.hasOwn(properties, key))) {
              return { error: 'Parameter tidak dikenal.' };
            }
            return run(input);
          },
        }, { signal });
      } catch (error) {
        console.warn('WebMCP', name, error);
      }
    }

    register('list_narita_products', 'Read Narita products and selected pack counts. Null stock means availability is unknown.', {}, true, list);
    const counts = Object.fromEntries(products.map(({ id, name, grams }) =>
      [id, { type: 'integer', minimum: 0, description: name + ' ' + grams + ' g' }]));
    register('stage_narita_quantities', 'Set specified pack counts for shopper review. Zero clears a line. Other lines stay unchanged. Does not submit or pay.', counts, false, input => {
      if (!Object.keys(input).length || fields.some(field => field.disabled || field.readOnly)) {
        return { error: 'Jumlah tidak dapat diubah.' };
      }
      // Packs of the same variety share stock. Validate the full selection before editing.
      const used = new Map();
      let weight = 0;
      for (const { id, grams, stock, field } of products) {
        const count = Object.hasOwn(input, id) ? input[id] : quantity(field);
        if (!Number.isSafeInteger(count) || count < 0) {
          return { error: 'Gunakan bilangan bulat mulai dari nol.', id };
        }
        const total = (used.get(stock) || 0) + count * grams;
        if (!Number.isFinite(available(stock)) || total > available(stock)) {
          return { error: 'Stok belum diketahui atau tidak cukup.', id };
        }
        used.set(stock, total);
        weight += count * grams;
      }
      if (form.elements.method.value === 'kantor_pos' && weight > 50000) {
        return { error: 'Maksimal 50 kg untuk pengiriman Kantor Pos.' };
      }
      for (const field of fields) {
        if (!Object.hasOwn(input, field.name)) continue;
        field.value = input[field.name];
        field.removeAttribute('aria-invalid');
      }
      form.dispatchEvent(new Event('input', { bubbles: true }));
      return list();
    });
  }

  document.addEventListener('htmx:after:swap', sync);
  sync();
})();
