# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.336'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.336/aviary_v1.0.336_darwin_arm64.tar.gz'
      sha256 '532ce825d6f70b468c6e8e14c274c835fd26057d325ca7f0052297cf8cde067e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.336/aviary_v1.0.336_darwin_amd64.tar.gz'
      sha256 'f02df99cb1fa0095a8a134cab8858432e7ee0e91a05d1439ccd763ea09e4f660'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.336/aviary_v1.0.336_linux_arm64.tar.gz'
      sha256 '6e646338177308e05d667d3f677d874a66e4c8337c78d2491efe6919bef4a5f8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.336/aviary_v1.0.336_linux_amd64.tar.gz'
      sha256 '41d9b5edc3f7ccdc681a1466b8a9d9f41fc9a5ba69750f186f21e1483f89ef36'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
