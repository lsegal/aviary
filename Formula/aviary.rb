# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.349'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.349/aviary_v1.0.349_darwin_arm64.tar.gz'
      sha256 'e749439d3069aa72aa214ee169e4ba483371d26b4113f172b786fdee9ace5c5e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.349/aviary_v1.0.349_darwin_amd64.tar.gz'
      sha256 '62293c27da97a995e67350eac463ad4c536ded444832600ceeb8aec9b28af232'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.349/aviary_v1.0.349_linux_arm64.tar.gz'
      sha256 'f53dc52947b2f10464c2f7fc10ef27b000296d1b46827b2392a39c9842b8fd8f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.349/aviary_v1.0.349_linux_amd64.tar.gz'
      sha256 '5823ac367a6d16da4354dae70ec136f506a9e8a69a1d66a15b18656c34d0707a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
