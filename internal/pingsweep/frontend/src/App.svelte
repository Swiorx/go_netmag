<script>
    import { fade } from 'svelte/transition';

    let activeTab = 'scanner'; 

    let ip = "192.168.11.1";
    let subnet = "24";
    let mode = "2"; 
    let isScanning = false;
    let showResults = false; 
    let scanResults = [];
    let scanSummary = "";

    let cidrInput = "192.168.123.0/18";
    let subnetData = null;
    let subnetError = "";

    const cardStyle = "bg-[#111113] border border-zinc-800 rounded-lg shadow-sm p-6 w-full";
    const inputStyle = "w-full h-10 bg-[#09090b] border border-zinc-800 rounded-md px-3 text-sm focus:border-indigo-500 focus:ring-1 focus:ring-indigo-500 outline-none text-zinc-200 transition-all";
    const btnPrimary = "btn-ripple relative overflow-hidden w-full h-10 bg-indigo-600 hover:bg-indigo-500 text-white font-medium rounded-md text-sm transition-colors shadow-sm disabled:opacity-50 disabled:cursor-not-allowed";
    const btnSecondary = "btn-ripple relative overflow-hidden h-10 bg-zinc-800 hover:bg-zinc-700 text-white font-medium px-6 rounded-md text-sm transition-colors border border-zinc-700 shrink-0";
    const tabStyle = "btn-ripple relative overflow-hidden px-6 py-2 rounded font-medium text-sm transition-all duration-200";

    async function startScan() {
        isScanning = true;
        showResults = false;
        scanResults = [];
        scanSummary = "Initializing ICMP sweep...";

        try {
            const res = await fetch('/scan', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ ip, subnet, option: mode })
            });
            if (!res.ok) throw new Error("Server error");
            const data = await res.json();
            scanResults = data.results || [];
            scanSummary = `Scan complete. Evaluated ${data.total_scanned} IPs in ${data.duration}. Active hosts: ${scanResults.length}.`;
            showResults = true; 
        } catch (error) {
            scanSummary = "Error: Connection to backend failed.";
        } finally {
            isScanning = false;
        }
    }

    async function calculateSubnet() {
        subnetError = "";
        try {
            const res = await fetch('/subnet', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ cidr: cidrInput })
            });
            if (!res.ok) throw new Error("Invalid CIDR format (e.g., 192.168.1.0/24)");
            subnetData = await res.json();
        } catch (error) {
            subnetError = error.message;
        }
    }
</script>

<div class="max-w-3xl w-full mx-auto mt-12 px-4 flex flex-col items-center">
    
    <div class="bg-[#111113] border border-zinc-800 p-1 rounded-md inline-flex space-x-1 mb-8 w-max">
        <button 
            class="{tabStyle} {activeTab === 'scanner' ? 'bg-zinc-800 text-zinc-100 shadow-sm' : 'text-zinc-500 hover:text-zinc-300'}"
            on:click={() => activeTab = 'scanner'}>
            Ping Sweep
        </button>
        <button 
            class="{tabStyle} {activeTab === 'subnet' ? 'bg-zinc-800 text-zinc-100 shadow-sm' : 'text-zinc-500 hover:text-zinc-300'}"
            on:click={() => activeTab = 'subnet'}>
            Subnet Calculator
        </button>
    </div>

    {#if activeTab === 'scanner'}
        <div class="w-full" in:fade={{ duration: 250 }}>
            <div class={cardStyle}>
                
                <div class="grid grid-cols-1 md:grid-cols-2 gap-5 mb-6">
                    <div>
                        <label class="block text-xs font-semibold mb-2 text-zinc-400 uppercase tracking-wider">Base IP Address</label>
                        <input type="text" bind:value={ip} class={inputStyle} />
                    </div>
                    <div>
                        <label class="block text-xs font-semibold mb-2 text-zinc-400 uppercase tracking-wider">Subnet Mask</label>
                        <select bind:value={subnet} class={inputStyle}>
                            <option value="24">/24 (254 Hosts)</option>
                            <option value="18">/18 (16,384 Hosts)</option>
                            <option value="16">/16 (65,536 Hosts)</option>
                            <option value="12">/12 (1,048,576 Hosts)</option>
                        </select>
                    </div>
                </div>

                <div class="mb-6 flex flex-col items-center">
                    <label class="block text-xs font-semibold mb-3 text-zinc-400 uppercase tracking-wider text-center">Target Scope</label>
                    <div class="flex flex-wrap justify-center gap-6 text-sm text-zinc-300">
                        <label class="flex items-center space-x-2 cursor-pointer hover:text-indigo-400 transition-colors">
                            <input type="radio" bind:group={mode} value="2" class="accent-indigo-500 w-4 h-4 bg-zinc-900 border-zinc-700">
                            <span>Entire Subnet</span>
                        </label>
                        <label class="flex items-center space-x-2 cursor-pointer hover:text-indigo-400 transition-colors">
                            <input type="radio" bind:group={mode} value="1" class="accent-indigo-500 w-4 h-4 bg-zinc-900 border-zinc-700">
                            <span>IP to Subnet End</span>
                        </label>
                        <label class="flex items-center space-x-2 cursor-pointer hover:text-indigo-400 transition-colors">
                            <input type="radio" bind:group={mode} value="3" class="accent-indigo-500 w-4 h-4 bg-zinc-900 border-zinc-700">
                            <span>Single Target</span>
                        </label>
                    </div>
                </div>

                <button on:click={startScan} disabled={isScanning} class={btnPrimary}>
                    {isScanning ? 'Executing Scan...' : 'Initiate Sweep'}
                </button>

                {#if isScanning || showResults}
                    <div class="mt-6 mb-4 p-3 bg-zinc-900 border border-zinc-800 rounded-md text-zinc-300 text-sm flex items-center" 
                         in:fade={{ duration: 300 }}>
                        <span class="w-2 h-2 rounded-full mr-3 {isScanning ? 'bg-amber-500 animate-pulse' : 'bg-emerald-500'}"></span>
                        {scanSummary}
                    </div>
                {/if}

                {#if showResults && scanResults.length > 0}
                    <div class="rounded-md border border-zinc-800 bg-zinc-900 overflow-hidden" 
                         in:fade={{ duration: 400 }}>
                        <div class="max-h-[40vh] overflow-y-auto custom-scroll w-full block bg-[#09090b]">
                            <table class="w-full text-left text-sm whitespace-nowrap">
                                <thead class="sticky top-0 z-20 bg-zinc-900 shadow-sm">
                                    <tr>
                                        <th class="py-3 px-4 font-semibold text-zinc-300 border-b border-zinc-800">IP Address</th>
                                        <th class="py-3 px-4 font-semibold text-zinc-300 border-b border-zinc-800">Hostname</th>
                                        <th class="py-3 px-4 font-semibold text-zinc-300 border-b border-zinc-800 text-right">Latency</th>
                                    </tr>
                                </thead>
                                <tbody class="divide-y divide-zinc-800/60">
                                    {#each scanResults as host}
                                        <tr class="hover:bg-zinc-800/40 transition-colors">
                                            <td class="py-2.5 px-4 font-mono text-indigo-400">{host.ip}</td>
                                            <td class="py-2.5 px-4 text-zinc-400">{host.hostname}</td>
                                            <td class="py-2.5 px-4 text-zinc-500 font-mono text-right">{host.time}</td>
                                        </tr>
                                    {/each}
                                </tbody>
                            </table>
                        </div>
                    </div>
                {/if}
            </div>
        </div>
    {/if}

    {#if activeTab === 'subnet'}
        <div class="w-full" in:fade={{ duration: 250 }}>
            <div class={cardStyle}>
                <div class="mb-2">
                    <label class="block text-xs font-semibold mb-2 text-zinc-400 uppercase tracking-wider">Network / CIDR</label>
                    <div class="flex gap-3 items-center">
                        <div class="flex-1">
                            <input type="text" bind:value={cidrInput} placeholder="192.168.1.0/24" class="{inputStyle} font-mono" />
                        </div>
                        <button on:click={calculateSubnet} class={btnSecondary}>Calculate</button>
                    </div>
                </div>

                {#if subnetError}
                    <div class="mt-4 text-red-400 text-sm p-3 bg-red-950/30 border border-red-900/50 rounded-md" 
                         in:fade={{ duration: 200 }}>{subnetError}</div>
                {/if}

                <div class="mt-6 p-5 rounded-md bg-[#09090b] border border-zinc-800 space-y-5 transition-colors duration-500 {subnetData ? 'border-zinc-700' : ''}">
                    <div class="grid grid-cols-2 gap-6 text-sm">
                        <div>
                            <div class="text-zinc-500 mb-1 text-xs uppercase font-semibold">Base IP</div>
                            <div class="font-mono {subnetData ? 'text-zinc-200' : 'text-zinc-700'}">{subnetData ? subnetData.ip : '---.---.---.---'}</div>
                        </div>
                        <div>
                            <div class="text-zinc-500 mb-1 text-xs uppercase font-semibold">Network</div>
                            <div class="font-mono {subnetData ? 'text-indigo-400' : 'text-zinc-700'}">{subnetData ? subnetData.network : '---.---.---.---'}</div>
                        </div>
                        <div>
                            <div class="text-zinc-500 mb-1 text-xs uppercase font-semibold">Subnet Mask</div>
                            <div class="font-mono {subnetData ? 'text-zinc-200' : 'text-zinc-700'}">{subnetData ? subnetData.mask : '---.---.---.---'}</div>
                        </div>
                        <div>
                            <div class="text-zinc-500 mb-1 text-xs uppercase font-semibold">Broadcast</div>
                            <div class="font-mono {subnetData ? 'text-zinc-200' : 'text-zinc-700'}">{subnetData ? subnetData.broadcast : '---.---.---.---'}</div>
                        </div>
                    </div>
                    <div class="pt-4 border-t border-zinc-800">
                        <div class="flex justify-between items-center">
                            <div>
                                <div class="text-zinc-500 text-xs uppercase font-semibold mb-1">Host Range</div>
                                <div class="font-mono {subnetData ? 'text-zinc-400' : 'text-zinc-700'} text-sm">{subnetData ? `${subnetData.min_host} - ${subnetData.max_host}` : '...'}</div>
                            </div>
                            <div class="text-right">
                                <div class="text-zinc-500 text-xs uppercase font-semibold mb-1">Usable Hosts</div>
                                <div class="font-mono {subnetData ? 'text-emerald-500' : 'text-zinc-700'} font-medium text-lg">{subnetData ? subnetData.hosts.toLocaleString() : '0'}</div>
                            </div>
                        </div>
                    </div>
                </div>
            </div>
        </div>
    {/if}
</div>

<style>
    :global(.btn-ripple::after) {
        content: ""; display: block; position: absolute; width: 100%; height: 100%;
        top: 0; left: 0; pointer-events: none;
        background-image: radial-gradient(circle, rgba(255,255,255,0.4) 10%, transparent 10.01%);
        background-repeat: no-repeat; background-position: 50%;
        transform: scale(10, 10); opacity: 0; transition: transform .5s, opacity 1s;
    }
    :global(.btn-ripple:active::after) {
        transform: scale(0, 0); opacity: 1; transition: 0s;
    }
</style>