# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.245'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.245/aviary_v1.0.245_darwin_arm64.tar.gz'
      sha256 '59302503a20246060262de32d102244b2b0fce76ecb1b82feb2f6eecdc033c3f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.245/aviary_v1.0.245_darwin_amd64.tar.gz'
      sha256 'c8f33a8df3e995b2ced711821b797056d66170d9ded3778b9d8311cc7bba3510'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.245/aviary_v1.0.245_linux_arm64.tar.gz'
      sha256 '77a36f531f307e76f9c3e45c883f1b8b13e96dc394451a1a328ee571b6e0eabf'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.245/aviary_v1.0.245_linux_amd64.tar.gz'
      sha256 'de9f891a5e28865da9cb8b1347bea0853199b5936466f0107fc8459b5dd8a1eb'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
