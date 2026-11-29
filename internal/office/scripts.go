package office

// comPreamble is the shared COM bootstrap: UTF-8 stdout so Chinese paths
// survive, a tab for the OK/ERR report format, and ProgID resolution, WPS first.
const comPreamble = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$tab = [char]9

# Return the first ProgID that can be created, or $null when none can.
function New-OfficeApp([string[]]$progIDs) {
    foreach ($id in $progIDs) {
        try {
            $type = [Type]::GetTypeFromProgID($id)
            if ($type) { return [Activator]::CreateInstance($type) }
        } catch { }
    }
    return $null
}
`

// convertScript converts the legacy files given as argv to OOXML next to them,
// printing OK<TAB>index<TAB>path or ERR<TAB>index<TAB>message per file.
const convertScript = comPreamble + `
$files = @($args)
$word = $null
$excel = $null
$wordTried = $false
$excelTried = $false
$failed = $false

for ($i = 0; $i -lt $files.Count; $i++) {
    $path = $files[$i]
    $ext = [IO.Path]::GetExtension($path).ToLowerInvariant()
    try {
        if ($ext -eq '.doc' -or $ext -eq '.wps' -or $ext -eq '.wpt') {
            if (-not $wordTried) {
                $wordTried = $true
                $word = New-OfficeApp @('KWPS.Application', 'Word.Application')
                if ($null -ne $word) {
                    try { $word.Visible = $false } catch { }
                    try { $word.DisplayAlerts = $false } catch { }
                }
            }
            if ($null -eq $word) { throw 'Word/WPS is required to convert this file.' }
            $target = [IO.Path]::ChangeExtension($path, '.docx')
            $doc = $word.Documents.Open($path, $false, $true)
            try { $doc.SaveAs($target, 12) } finally { try { $doc.Close(0) } catch { } }
            Write-Output ('OK' + $tab + $i + $tab + $target)
        } elseif ($ext -eq '.xls' -or $ext -eq '.et') {
            if (-not $excelTried) {
                $excelTried = $true
                $excel = New-OfficeApp @('Ket.Application', 'KET.Application', 'Excel.Application')
                if ($null -ne $excel) {
                    try { $excel.Visible = $false } catch { }
                    try { $excel.DisplayAlerts = $false } catch { }
                }
            }
            if ($null -eq $excel) { throw 'Excel/WPS is required to convert this file.' }
            $target = [IO.Path]::ChangeExtension($path, '.xlsx')
            $book = $excel.Workbooks.Open($path)
            try { $book.SaveAs($target, 51) } finally { try { $book.Close($false) } catch { } }
            Write-Output ('OK' + $tab + $i + $tab + $target)
        } else {
            throw 'Unsupported file type.'
        }
    } catch {
        $failed = $true
        $message = $_.Exception.Message -replace '\r?\n', ' '
        Write-Output ('ERR' + $tab + $i + $tab + $message)
    }
}

foreach ($app in @($word, $excel)) {
    if ($null -ne $app) {
        try { $app.Quit() } catch { }
        try { [void][Runtime.InteropServices.Marshal]::ReleaseComObject($app) } catch { }
    }
}
if ($failed) { exit 1 }
exit 0
`

// openScript opens the single file given as argv in WPS or Office, visible, and
// leaves the application running with the document loaded.
const openScript = comPreamble + `
$path = $args[0]
$ext = [IO.Path]::GetExtension($path).ToLowerInvariant()
try {
    if ($ext -eq '.xls' -or $ext -eq '.xlsx' -or $ext -eq '.et') {
        $app = New-OfficeApp @('Ket.Application', 'KET.Application', 'Excel.Application')
        if ($null -eq $app) { throw 'Excel/WPS is required to open this file.' }
        $app.Visible = $true
        $app.DisplayAlerts = $false
        $app.Workbooks.Open($path) | Out-Null
    } else {
        $app = New-OfficeApp @('KWPS.Application', 'Word.Application')
        if ($null -eq $app) { throw 'Word/WPS is required to open this file.' }
        $app.Visible = $true
        $app.DisplayAlerts = $false
        $app.Documents.Open($path) | Out-Null
    }
    Write-Output ('OK' + $tab + '0' + $tab + $path)
} catch {
    $message = $_.Exception.Message -replace '\r?\n', ' '
    Write-Output ('ERR' + $tab + '0' + $tab + $message)
    exit 1
}
exit 0
`
