//go:build darwin && cgo

#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>
#import <ImageIO/ImageIO.h>
#import <PDFKit/PDFKit.h>
#import <Vision/Vision.h>
#import <limits.h>
#import <math.h>
#import <string.h>
#import "bridge.h"

struct native_document {
    CFTypeRef pdf;
    CGImageSourceRef image;
};

void native_close(native_document *doc) {
    if (doc->pdf) CFRelease(doc->pdf);
    if (doc->image) CFRelease(doc->image);
    free(doc);
}

const char *native_open(const char *path, int is_pdf, native_document **out, int *count) {
    @autoreleasepool {
        NSURL *url = [NSURL fileURLWithFileSystemRepresentation:path isDirectory:NO relativeToURL:nil];
        native_document *doc = calloc(1, sizeof(*doc));
        if (!doc) return "not enough memory to open the input";
        const char *error = NULL;
        if (is_pdf) {
            PDFDocument *pdf = [[PDFDocument alloc] initWithURL:url];
            if (!pdf) error = "cannot read PDF";
            else if (pdf.isLocked) error = "password-protected PDF is unsupported";
            else {
                size_t pages = pdf.pageCount;
                if (pages < 1 || pages > INT_MAX) error = "invalid PDF page count";
                else {
                    doc->pdf = CFBridgingRetain(pdf);
                    *count = (int)pages;
                }
            }
        } else {
            doc->image = CGImageSourceCreateWithURL((__bridge CFURLRef)url, NULL);
            if (!doc->image) error = "cannot read image";
            else {
                CFStringRef type = CGImageSourceGetType(doc->image);
                if (!type || (!CFEqual(type, CFSTR("public.png")) && !CFEqual(type, CFSTR("public.jpeg"))))
                    error = "input bytes do not contain a PNG or JPEG image";
                else if (CGImageSourceGetCount(doc->image) != 1) error = "multi-frame or empty images are unsupported";
                else *count = 1;
            }
        }
        if (error) {
            native_close(doc);
            return error;
        }
        *out = doc;
        return NULL;
    }
}

const char *native_page_info(native_document *doc, int index, int dpi, page_info *info) {
    @autoreleasepool {
        double width, height;
        if (doc->pdf) {
            CGPDFPageRef page = [(__bridge PDFDocument *)doc->pdf pageAtIndex:index].pageRef;
            if (!page) return "cannot read PDF page";
            CGRect box = CGRectIntersection(CGPDFPageGetBoxRect(page, kCGPDFCropBox), CGPDFPageGetBoxRect(page, kCGPDFMediaBox));
            if (CGRectIsNull(box) || CGRectIsEmpty(box)) return "empty PDF page";
            double unit = 1;
            CGPDFReal userUnit;
            if (CGPDFDictionaryGetNumber(CGPDFPageGetDictionary(page), "UserUnit", &userUnit) && userUnit > 0) unit = userUnit;
            int rotation = CGPDFPageGetRotationAngle(page);
            if (rotation % 90 != 0) return "unsupported PDF page rotation";
            int sideways = rotation % 180 != 0;
            info->point_width = unit * (sideways ? box.size.height : box.size.width);
            info->point_height = unit * (sideways ? box.size.width : box.size.height);
            width = ceil(info->point_width * dpi / 72);
            height = ceil(info->point_height * dpi / 72);
        } else {
            NSDictionary *properties = CFBridgingRelease(CGImageSourceCopyPropertiesAtIndex(doc->image, 0, NULL));
            double rawWidth = [properties[(__bridge NSString *)kCGImagePropertyPixelWidth] doubleValue];
            double rawHeight = [properties[(__bridge NSString *)kCGImagePropertyPixelHeight] doubleValue];
            NSInteger orientation = [properties[(__bridge NSString *)kCGImagePropertyOrientation] integerValue];
            bool sideways = orientation >= 5 && orientation <= 8;
            width = sideways ? rawHeight : rawWidth;
            height = sideways ? rawWidth : rawHeight;
            info->point_width = width;
            info->point_height = height;
        }
        if (!isfinite(width) || !isfinite(height) || width < 1 || height < 1 ||
            width > 32768 || height > 32768 || width * height > 48.0 * 1024 * 1024) return "page is empty or exceeds the 48-megapixel render limit";
        info->width = (int)width;
        info->height = (int)height;
        return NULL;
    }
}

const char *native_draw(native_document *doc, int index, page_info info, unsigned char *rgba) {
    @autoreleasepool {
        CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
        if (!space) return "cannot initialize sRGB";
        CGContextRef ctx = CGBitmapContextCreate(rgba, info.width, info.height, 8, (size_t)info.width*4, space, kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big);
        CGColorSpaceRelease(space);
        if (!ctx) return "cannot allocate page renderer";
        CGRect bounds = CGRectMake(0, 0, info.width, info.height);
        CGContextSetRGBFillColor(ctx, 1, 1, 1, 1);
        CGContextFillRect(ctx, bounds);
        const char *error = NULL;
        if (doc->pdf) {
            PDFPage *page = [(__bridge PDFDocument *)doc->pdf pageAtIndex:index];
            CGRect crop = CGRectIntersection(CGPDFPageGetBoxRect(page.pageRef, kCGPDFCropBox), CGPDFPageGetBoxRect(page.pageRef, kCGPDFMediaBox));
            bool sideways = page.rotation % 180 != 0;
            CGContextScaleCTM(ctx, bounds.size.width/(sideways ? crop.size.height : crop.size.width),
                                   bounds.size.height/(sideways ? crop.size.width : crop.size.height));
            // An annotation can visually cover sensitive text in the underlying page stream.
            page.displaysAnnotations = YES;
            [page drawWithBox:kPDFDisplayBoxCropBox toContext:ctx];
        } else {
            NSDictionary *options = @{
                (__bridge NSString *)kCGImageSourceCreateThumbnailFromImageAlways: @YES,
                (__bridge NSString *)kCGImageSourceCreateThumbnailWithTransform: @YES,
                (__bridge NSString *)kCGImageSourceThumbnailMaxPixelSize: @(MAX(info.width, info.height)),
                (__bridge NSString *)kCGImageSourceShouldCacheImmediately: @YES
            };
            CGImageRef image = CGImageSourceCreateThumbnailAtIndex(doc->image, 0, (__bridge CFDictionaryRef)options);
            if (!image) error = "cannot decode image pixels";
            else {
                CGContextDrawImage(ctx, bounds, image);
                CGImageRelease(image);
            }
        }
        CGContextRelease(ctx);
        return error;
    }
}

static NSDictionary *normalizedBox(CGRect bounds) {
    CGRect box = CGRectIntersection(bounds, CGRectMake(0, 0, 1, 1));
    if (CGRectIsNull(box) || CGRectIsEmpty(box)) return nil;
    return @{@"X":@(CGRectGetMinX(box)), @"Y":@(1-CGRectGetMaxY(box)),
             @"W":@(box.size.width), @"H":@(box.size.height)};
}

const char *native_detect(const unsigned char *rgba, int width, int height, int stride, char **out_json) {
    @autoreleasepool {
        // Copy only populated bytes: the last row of a Go subimage may have no trailing stride.
        NSData *pixels = [NSData dataWithBytes:rgba length:(size_t)(height-1)*stride+(size_t)width*4];
        CGDataProviderRef provider = CGDataProviderCreateWithCFData((__bridge CFDataRef)pixels);
        CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
        CGImageRef img = (provider && space) ? CGImageCreate(width, height, 8, 32, stride, space,
            kCGImageAlphaLast | kCGBitmapByteOrder32Big, provider, NULL, false, kCGRenderingIntentDefault) : NULL;
        if (space) CGColorSpaceRelease(space);
        if (provider) CGDataProviderRelease(provider);
        if (!img) return "cannot create Vision input image";
        VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCGImage:img options:@{}];
        CGImageRelease(img);

        // Adapted from Local Privacy Workbench's scripts/ocr.m; Vision observations are converted
        // to top-left boxes on the same upright pixels used for export.
        VNRecognizeTextRequest *text = [[VNRecognizeTextRequest alloc] init];
        text.recognitionLevel = VNRequestTextRecognitionLevelAccurate;
        text.recognitionLanguages = @[@"zh-Hans", @"zh-Hant", @"en-US"];
        text.usesLanguageCorrection = YES;
        VNDetectBarcodesRequest *barcodes = [[VNDetectBarcodesRequest alloc] init];
        NSError *error = nil;
        if (![handler performRequests:@[text, barcodes] error:&error] || error || !text.results)
            return "Apple Vision could not analyze the page";
        NSMutableArray *items = [NSMutableArray array];
        NSCharacterSet *whitespace = [NSCharacterSet whitespaceAndNewlineCharacterSet];
        for (VNRecognizedTextObservation *line in text.results) {
            VNRecognizedText *best = [line topCandidates:1].firstObject;
            if (!best) return "Vision returned text without a recognized value";
            NSDictionary *lineBox = normalizedBox(line.boundingBox);
            if (!lineBox) return "Vision returned invalid text bounds";
            NSString *value = best.string;
            NSMutableArray *glyphs = [NSMutableArray array];
            // Vision takes UTF-16 ranges; Go's regexp offsets index the original UTF-8 bytes.
            __block NSUInteger offset = 0;
            [value enumerateSubstringsInRange:NSMakeRange(0, value.length)
                                      options:NSStringEnumerationByComposedCharacterSequences
                                   usingBlock:^(NSString *part, NSRange range, NSRange enclosingRange, BOOL *stop) {
                NSUInteger start = offset;
                offset += [part lengthOfBytesUsingEncoding:NSUTF8StringEncoding];
                if ([part rangeOfCharacterFromSet:whitespace.invertedSet].location == NSNotFound) return;
                VNRectangleObservation *rect = [best boundingBoxForRange:range error:nil];
                NSDictionary *box = rect ? normalizedBox(rect.boundingBox) : nil;
                if (box) [glyphs addObject:@{@"Start":@(start), @"End":@(offset), @"Box":box}];
            }];
            [items addObject:@{@"Kind":@"text", @"Text":value, @"Box":lineBox, @"Glyphs":glyphs}];
        }
        for (VNBarcodeObservation *code in barcodes.results) {
            NSDictionary *box = normalizedBox(code.boundingBox);
            if (box) {
                [items addObject:@{@"Kind":@"barcode", @"Text":@"", @"Box":box, @"Glyphs":@[]}];
            }
        }
        NSData *json = [NSJSONSerialization dataWithJSONObject:items options:0 error:&error];
        if (!json) return "cannot serialize Vision observations";
        *out_json = malloc(json.length + 1);
        if (!*out_json) return "not enough memory for Vision observations";
        memcpy(*out_json, json.bytes, json.length);
        (*out_json)[json.length] = 0;
        return NULL;
    }
}
