# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.37'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.37/aviary_v1.0.37_darwin_arm64.tar.gz'
      sha256 '3dc9d18ee9d8c91c653c68e7f0c16fd51e0c5d20002b64fcb5875e0f45db9840'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.37/aviary_v1.0.37_darwin_amd64.tar.gz'
      sha256 'ff72645f3ea2f5ab5aea5225695ccabd17800d374552188c3590116cbc3d0b18'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.37/aviary_v1.0.37_linux_arm64.tar.gz'
      sha256 '2b65dadafa8fb447c63dcca246a737a34ae25fdbc1986ae07aaa68b00e6e2138'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.37/aviary_v1.0.37_linux_amd64.tar.gz'
      sha256 '984c243d0bc10e5aabffb9d6f5973345ef219a2d42b9c16320c85db0adc54a04'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
