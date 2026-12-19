# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.228'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.228/aviary_v1.0.228_darwin_arm64.tar.gz'
      sha256 '4e113e6bea8c70bfec913bd64ea6e57d7e04e2ac223aa9deb2024a27a4d4e5d1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.228/aviary_v1.0.228_darwin_amd64.tar.gz'
      sha256 '396b2b6e50c55460a468f2989b84b0565455f18be15ee5dc6ae8b42d40c1eb34'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.228/aviary_v1.0.228_linux_arm64.tar.gz'
      sha256 '66bc3cbcd0208de5fe57ec45cd446a0ca3cc1b55a71e0d5577e598d6f769937f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.228/aviary_v1.0.228_linux_amd64.tar.gz'
      sha256 '7e55337c3aca63d20ebf7c7e812f74912e9703e9a48e9c14ded3af6202a11f87'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
