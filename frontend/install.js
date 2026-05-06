(() => {
  const root = document.getElementById('installApp');
  const mailEnabled = !!root.querySelector('#mailEnabled')?.checked;
  const transport = root.querySelector('#mailTransport')?.value || 'smtp';
  const auth = !!root.querySelector('#smtpAuth')?.checked;
  Vue.createApp({data: () => ({mailEnabled, transport, auth})}).mount(root);
})();
