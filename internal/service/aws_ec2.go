package service

import (
	"context"
	"fmt"
	"log"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	appconfig "github.com/minha/ec2-idp/internal/config"
)

// AWSEC2Client implements EC2Client using real AWS SDK calls
type AWSEC2Client struct {
	client          *ec2.Client
	defaultAMI      string
	subnetID        string
	securityGroupID string
	keyPairName     string
}

// NewAWSEC2Client creates a new AWS EC2 client with the provided configuration.
// Uses static credentials from access key and secret key.
func NewAWSEC2Client(cfg *appconfig.AWSConfig) (*AWSEC2Client, error) {
	// Create static credentials provider
	staticCreds := credentials.NewStaticCredentialsProvider(
		cfg.AccessKeyID,
		cfg.SecretAccessKey,
		"", // session token (empty for long-term credentials)
	)

	// Load AWS config with static credentials
	awsCfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion(cfg.Region),
		config.WithCredentialsProvider(staticCreds),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	client := ec2.NewFromConfig(awsCfg)

	return &AWSEC2Client{
		client:          client,
		defaultAMI:      cfg.DefaultAMI,
		subnetID:        cfg.SubnetID,
		securityGroupID: cfg.SecurityGroupID,
		keyPairName:     cfg.KeyPairName,
	}, nil
}

// LaunchInstance creates a new EC2 instance and returns its instance ID.
func (c *AWSEC2Client) LaunchInstance(ctx context.Context, instanceType, name string) (string, error) {
	input := &ec2.RunInstancesInput{
		ImageId:      aws.String(c.defaultAMI),
		InstanceType: types.InstanceType(instanceType),
		MinCount:     aws.Int32(1),
		MaxCount:     aws.Int32(1),
		TagSpecifications: []types.TagSpecification{
			{
				ResourceType: types.ResourceTypeInstance,
				Tags: []types.Tag{
					{Key: aws.String("Name"), Value: aws.String(name)},
					{Key: aws.String("ManagedBy"), Value: aws.String("ec2-idp")},
				},
			},
		},
	}

	// Add optional subnet if configured
	if c.subnetID != "" {
		input.SubnetId = aws.String(c.subnetID)
	}

	// Add optional security group if configured
	if c.securityGroupID != "" {
		input.SecurityGroupIds = []string{c.securityGroupID}
	}

	// Add optional key pair if configured
	if c.keyPairName != "" {
		input.KeyName = aws.String(c.keyPairName)
	}

	result, err := c.client.RunInstances(ctx, input)
	if err != nil {
		return "", fmt.Errorf("failed to launch instance: %w", err)
	}

	if len(result.Instances) == 0 {
		return "", fmt.Errorf("no instance returned from RunInstances")
	}

	instanceID := aws.ToString(result.Instances[0].InstanceId)
	log.Printf("[AWSEC2] Launched instance %s (type: %s, name: %s)", instanceID, instanceType, name)

	return instanceID, nil
}

// StartInstance starts a stopped EC2 instance.
func (c *AWSEC2Client) StartInstance(ctx context.Context, instanceID string) error {
	input := &ec2.StartInstancesInput{
		InstanceIds: []string{instanceID},
	}

	_, err := c.client.StartInstances(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to start instance %s: %w", instanceID, err)
	}

	log.Printf("[AWSEC2] Started instance %s", instanceID)
	return nil
}

// StopInstance stops a running EC2 instance.
func (c *AWSEC2Client) StopInstance(ctx context.Context, instanceID string) error {
	input := &ec2.StopInstancesInput{
		InstanceIds: []string{instanceID},
	}

	_, err := c.client.StopInstances(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to stop instance %s: %w", instanceID, err)
	}

	log.Printf("[AWSEC2] Stopped instance %s", instanceID)
	return nil
}

// TerminateInstance terminates an EC2 instance.
func (c *AWSEC2Client) TerminateInstance(ctx context.Context, instanceID string) error {
	input := &ec2.TerminateInstancesInput{
		InstanceIds: []string{instanceID},
	}

	_, err := c.client.TerminateInstances(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to terminate instance %s: %w", instanceID, err)
	}

	log.Printf("[AWSEC2] Terminated instance %s", instanceID)
	return nil
}
