package com.customs.gateway.controller;

import com.customs.gateway.dto.CustomsSubmissionRequest;
import com.customs.gateway.dto.CustomsSubmissionResponse;
import com.customs.gateway.service.DataMaskingService;
import com.customs.gateway.service.MockCustomsService;
import com.customs.gateway.service.SignatureService;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;

import javax.validation.Valid;
import java.util.HashMap;
import java.util.Map;
import java.util.UUID;

@RestController
@RequestMapping("/api/v1/customs")
public class CustomsController {
    private static final Logger logger = LoggerFactory.getLogger(CustomsController.class);

    @Autowired
    private DataMaskingService dataMaskingService;

    @Autowired
    private SignatureService signatureService;

    @Autowired
    private MockCustomsService mockCustomsService;

    @PostMapping("/submit")
    public ResponseEntity<CustomsSubmissionResponse> submitDeclaration(
            @Valid @RequestBody CustomsSubmissionRequest request,
            @RequestHeader(value = "X-Signature", required = false) String signature,
            @RequestHeader(value = "X-Timestamp", required = false) Long timestamp) {

        logger.info("Received customs submission request: declarationNo={}", request.getDeclarationNo());

        CustomsSubmissionRequest maskedRequest = maskSensitiveData(request);
        logger.info("Sensitive data masked: recipientName={}, recipientPhone={}",
                maskedRequest.getRecipientName(), maskedRequest.getRecipientPhone());

        long currentTimestamp = System.currentTimeMillis();
        Map<String, Object> dataMap = buildSignatureData(maskedRequest);
        String generatedSignature = signatureService.generateSignature(dataMap, currentTimestamp);
        logger.debug("Generated signature for customs submission: {}", generatedSignature);

        String encryptedData = signatureService.encrypt(maskedRequest.getDeclarationNo());
        logger.debug("Encrypted declarationNo: {}", encryptedData);

        CustomsSubmissionResponse response = mockCustomsService.submitToCustoms(maskedRequest);

        if (response.isSuccess()) {
            logger.info("Customs submission successful: declarationNo={}, receiptNo={}",
                    request.getDeclarationNo(), response.getCustomsReceiptNo());
        } else {
            logger.warn("Customs submission failed: declarationNo={}, message={}",
                    request.getDeclarationNo(), response.getMessage());
        }

        return ResponseEntity.ok(response);
    }

    @GetMapping("/status/{submissionId}")
    public ResponseEntity<Map<String, Object>> getSubmissionStatus(@PathVariable String submissionId) {
        logger.info("Querying submission status: submissionId={}", submissionId);

        Map<String, Object> status = new HashMap<>();
        status.put("submissionId", submissionId);
        status.put("status", "SUCCESS");
        status.put("customsStatus", "已放行");
        status.put("checkedAt", java.time.Instant.now().toString());

        return ResponseEntity.ok(status);
    }

    private CustomsSubmissionRequest maskSensitiveData(CustomsSubmissionRequest request) {
        CustomsSubmissionRequest masked = new CustomsSubmissionRequest();
        masked.setDeclarationId(request.getDeclarationId());
        masked.setDeclarationNo(request.getDeclarationNo());
        masked.setCustomsPort(request.getCustomsPort());
        masked.setTotalDeclaredValue(request.getTotalDeclaredValue());
        masked.setTotalTax(request.getTotalTax());
        masked.setRecipientName(dataMaskingService.maskName(request.getRecipientName()));
        masked.setRecipientPhone(dataMaskingService.maskPhone(request.getRecipientPhone()));
        masked.setRecipientIdCard(dataMaskingService.maskIdCard(request.getRecipientIdCard()));
        masked.setRecipientAddress(dataMaskingService.maskAddress(request.getRecipientAddress()));
        masked.setItems(request.getItems());
        return masked;
    }

    private Map<String, Object> buildSignatureData(CustomsSubmissionRequest request) {
        Map<String, Object> data = new HashMap<>();
        data.put("declarationId", request.getDeclarationId());
        data.put("declarationNo", request.getDeclarationNo());
        data.put("customsPort", request.getCustomsPort());
        data.put("totalDeclaredValue", request.getTotalDeclaredValue());
        data.put("totalTax", request.getTotalTax());
        return data;
    }
}
