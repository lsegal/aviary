# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.350'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.350/aviary_v1.0.350_darwin_arm64.tar.gz'
      sha256 '1626b7d68101b63f5c7dffdc3b05f5a1ec94f47324911d321f42a362d0e3358d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.350/aviary_v1.0.350_darwin_amd64.tar.gz'
      sha256 'df90d8d8a0ca2a298a0051568dd3cb2c5235082a8f2621a718f257b28642762c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.350/aviary_v1.0.350_linux_arm64.tar.gz'
      sha256 '1ea70eda337481a9cccf5f4585030b6fa0dd723846be2643a070ebfa07b59503'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.350/aviary_v1.0.350_linux_amd64.tar.gz'
      sha256 '771f33dd8e26e387541b3351a63ced4966eb49939a69e321f3a9d527f864853f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
