# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.317'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.317/aviary_v1.0.317_darwin_arm64.tar.gz'
      sha256 '174879f3b23fe4d3bc7931976fe45633f50cc1c6e86019a1d1130952199b0162'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.317/aviary_v1.0.317_darwin_amd64.tar.gz'
      sha256 'a8fbc73e4f871a7f17486b9cabb6b85ecdc96718fd58f2824c372c3e6c972d0c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.317/aviary_v1.0.317_linux_arm64.tar.gz'
      sha256 '96d6519d9e8f2071dd923e904e03e4f05bddaf871189440231b3efb41fc205f8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.317/aviary_v1.0.317_linux_amd64.tar.gz'
      sha256 'ce1d17fe5c540376805d76de92b0590f601f2eb669aa0b8871e4887db534b67f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
