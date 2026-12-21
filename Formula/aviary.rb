# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.265'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.265/aviary_v1.0.265_darwin_arm64.tar.gz'
      sha256 'be9e7205ba690efd5fb88e2a6dc3a3fda5673f672d84736f3ccd40dc73bc46d2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.265/aviary_v1.0.265_darwin_amd64.tar.gz'
      sha256 '2fff285d1bc0e56d9cb4112abc0055674371fe008ea3f76e8b90d0c7c2341cb1'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.265/aviary_v1.0.265_linux_arm64.tar.gz'
      sha256 'dfb41b04b397d4ab3c63492628d540ec0084d95eeb0bdebb3e4729679e2ddcd2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.265/aviary_v1.0.265_linux_amd64.tar.gz'
      sha256 '60c426bdffcff65b682b8ca93a8ea37e6974616b64e206ab567d8bc808f16751'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
