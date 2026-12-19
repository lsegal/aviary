# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.220'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.220/aviary_v1.0.220_darwin_arm64.tar.gz'
      sha256 '6ac49953acea480aa4e8a40777a5a7fe37dd79dc85017f5df16ec73e474c7060'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.220/aviary_v1.0.220_darwin_amd64.tar.gz'
      sha256 '1e2decbcc5899e4b0072daf37a39533af1c6e79fb0c67c02dcd0aa91c17af673'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.220/aviary_v1.0.220_linux_arm64.tar.gz'
      sha256 '2fd32b294fb0f13cef6f10389582a1063f6cc8ab78ceef70f6833a15982b04ed'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.220/aviary_v1.0.220_linux_amd64.tar.gz'
      sha256 'a63602f53d05f1472826fe724db8139efc227d06a35f7fd8817010ee0da3ae7a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
