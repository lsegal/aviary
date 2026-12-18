# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.215'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.215/aviary_v1.0.215_darwin_arm64.tar.gz'
      sha256 '02531792c5767223f005a0186ff1e0c1b16e6b1ed5fa4fd0f540c1d3b17a457b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.215/aviary_v1.0.215_darwin_amd64.tar.gz'
      sha256 '7cc85029b9f1700750dc6176c79b55680e92ea0c627c04830a0690c018ecf5b8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.215/aviary_v1.0.215_linux_arm64.tar.gz'
      sha256 'c9ad0a6ef0c2260002927a7b20845a855fc2a7467a2caccef2394703c42de73a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.215/aviary_v1.0.215_linux_amd64.tar.gz'
      sha256 'f67f1d1cefaaf983d451a48a236774f2090411747026e376895e9c5c19960cd2'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
