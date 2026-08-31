# What an installed Windows says of itself, as look.sh has every other system do it. It comes in
# on stdin, which PowerShell reads a line at a time, so each thing is on a line of its own.
function say($about, $what) { "${about}: $what" }
$windows = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
$tcpip = Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters'

say id (Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Cryptography').MachineGuid
say name $env:COMPUTERNAME.ToLower()
say system (Get-CimInstance Win32_OperatingSystem).Caption
say edition "$($windows.EditionID) $($windows.InstallationType)"
say firmware @('', 'BIOS', 'UEFI')[(Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control').PEFirmwareType]
say root "disk $((Get-Partition -DriveLetter C).DiskNumber)"
say zone (Get-TimeZone).Id

Get-NetIPAddress -AddressFamily IPv4 | ForEach-Object { say address "$($_.InterfaceAlias) $($_.IPAddress)/$($_.PrefixLength) $(if ($_.PrefixOrigin -eq 'Dhcp') { 'lent' } else { 'fixed' })" }
Get-NetIPInterface -AddressFamily IPv4 | ForEach-Object { say mtu "$($_.InterfaceAlias) mtu $($_.NlMtu)" }
Get-NetRoute -DestinationPrefix 0.0.0.0/0 -ErrorAction SilentlyContinue | ForEach-Object { say 'way out' $_.NextHop }
(Get-DnsClientServerAddress -AddressFamily IPv4).ServerAddresses | Where-Object { $_ } | ForEach-Object { say 'name server' $_ }

Get-Service w32time | Where-Object StartType -eq Automatic | ForEach-Object { say 'keeps the time' $_.Name }
say 'time server' (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Services\W32Time\Parameters').NtpServer
say domain "$((Get-DnsClientGlobalSetting).SuffixSearchList) $($tcpip.Domain) $($tcpip.'NV Domain')"
Get-Content "$env:ProgramData\ssh\administrators_authorized_keys" | ForEach-Object { say key $_ }
