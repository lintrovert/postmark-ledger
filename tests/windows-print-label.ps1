param(
    [Parameter(Mandatory = $true)][string]$ImagePath,
    [string]$PrinterName = 'DP30P Label Printer',
    [switch]$Print
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$resolved = (Resolve-Path -LiteralPath $ImagePath).Path
$document = [System.Drawing.Printing.PrintDocument]::new()
$image = [System.Drawing.Image]::FromFile($resolved)
try {
    $document.PrinterSettings.PrinterName = $PrinterName
    if (-not $document.PrinterSettings.IsValid) { throw 'Printer is unavailable.' }
    $paper = @($document.PrinterSettings.PaperSizes | Where-Object { $_.PaperName -eq 'D 40 x 30 mm' })
    if ($paper.Count -ne 1) { throw 'The driver must expose exactly one D 40 x 30 mm paper size.' }
    $document.DefaultPageSettings.PaperSize = $paper[0]
    $document.DefaultPageSettings.Landscape = $false
    $document.DefaultPageSettings.Margins = [System.Drawing.Printing.Margins]::new(0, 0, 0, 0)
    $resolution = @($document.PrinterSettings.PrinterResolutions | Where-Object { $_.X -eq 300 -and $_.Y -eq 300 })
    if ($resolution.Count -eq 0) { throw '300 dpi resolution is required.' }
    $document.DefaultPageSettings.PrinterResolution = $resolution[0]
    $document.PrinterSettings.Copies = 1
    $document.DocumentName = 'QSL TEST 40x30 - ONE LABEL'
    $document.PrintController = [System.Drawing.Printing.StandardPrintController]::new()
    $document.add_PrintPage({
        param($sender, $eventArgs)
        $w = $eventArgs.PageBounds.Width * .254
        $h = $eventArgs.PageBounds.Height * .254
        if ([Math]::Abs($w - 40) -gt .3 -or [Math]::Abs($h - 30) -gt .3) { $eventArgs.Cancel = $true; throw "Unexpected driver page: $w x $h mm" }
        $graphics = $eventArgs.Graphics
        $graphics.PageUnit = [System.Drawing.GraphicsUnit]::Millimeter
        $graphics.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::NearestNeighbor
        $graphics.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::Half
        $left = -$eventArgs.PageSettings.HardMarginX * .254
        $top = -$eventArgs.PageSettings.HardMarginY * .254
        $graphics.DrawImage($image, [System.Drawing.RectangleF]::new($left, $top, 40, 30))
        $eventArgs.HasMorePages = $false
        Write-Output "Rendered one page: $w x $h mm; DPI $($graphics.DpiX)x$($graphics.DpiY); origin $left,$top mm"
    })
    Write-Output "Printer: $PrinterName; paper: $($paper[0].PaperName); image: $($image.Width)x$($image.Height); copies: 1"
    if ($Print) { $document.Print(); Write-Output 'Print API completed. Inspect the physical label to confirm output.' }
    else { Write-Output 'Dry run only. Supply -Print to send exactly one label.' }
} finally { $image.Dispose(); $document.Dispose() }
